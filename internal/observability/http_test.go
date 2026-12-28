package observability

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func captureHTTP(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		require.NoError(t, Shutdown(context.Background()))
	})
	require.NoError(t, Configure(t.Context(), Config{TraceSampleRatio: 1}))
	return &logs
}

func TestHTTPServerUsesMatchedRouteAndUUIDs(t *testing.T) {
	logs := captureHTTP(t)
	const pattern = "GET /v1/workspaces/{id}/sessions/{sid}"
	mux := http.NewServeMux()
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "canary-request", RequestIDFromContext(r.Context()))
		w.WriteHeader(http.StatusCreated)
		w.WriteHeader(http.StatusInternalServerError)
	})
	handler := HTTPServerMiddleware(mux)
	workspace, session := uuid.NewString(), uuid.NewString()
	for _, path := range []string{workspace + "/sessions/" + session, "canary-workspace/sessions/canary-session"} {
		req := httptest.NewRequest(http.MethodGet, "/v1/workspaces/"+path+"?q=canary-query", nil)
		req.Header.Set("User-Agent", "canary-agent")
		req.Header.Set("X-Request-ID", "canary-request")
		req.RemoteAddr = "canary-addr"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusCreated, rec.Code)
		require.Equal(t, "canary-request", rec.Header().Get("X-Request-ID"))
	}
	spans := RecentSpans(10)
	require.Len(t, spans, 2)
	for _, span := range spans {
		require.Equal(t, pattern, span.Attributes["http.route"])
		require.Equal(t, int64(http.StatusCreated), span.Attributes["http.status_code"])
	}
	require.Contains(t, fmt.Sprint(spans), workspace)
	require.Contains(t, fmt.Sprint(spans), session)
	require.Contains(t, logs.String(), workspace)
	require.Contains(t, logs.String(), session)
	require.NotContains(t, fmt.Sprint(spans), "canary")
	require.NotContains(t, logs.String(), "canary")
	metric := gatherMetric(t, getState(), "codeplane_http_server_requests_total", map[string]string{
		"method": "GET", "route": pattern, "status": "201",
	})
	require.Equal(t, 2.0, metric.GetCounter().GetValue())
}

func TestHTTPServerCommittedStatusAndPanic(t *testing.T) {
	logs := captureHTTP(t)
	for _, tc := range []struct {
		name   string
		write  func(http.ResponseWriter)
		status int
		body   string
	}{
		{"implicit", func(w http.ResponseWriter) { _, _ = w.Write([]byte("ok")) }, 200, "ok"},
		{"explicit", func(w http.ResponseWriter) { w.WriteHeader(202) }, 202, ""},
		{"flush", func(w http.ResponseWriter) { w.(http.Flusher).Flush() }, 200, ""},
		{"controller", func(w http.ResponseWriter) { require.NoError(t, http.NewResponseController(w).Flush()) }, 200, ""},
		{"uncommitted", func(http.ResponseWriter) {}, 500, "Internal Server Error\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := HTTPServerMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				tc.write(w)
				panic("canary-panic")
			}))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/canary-path", nil))
			require.Equal(t, tc.status, rec.Code)
			require.Equal(t, tc.body, rec.Body.String())
			spans := RecentSpans(1)
			require.Len(t, spans, 1)
			require.Equal(t, int64(tc.status), spans[0].Attributes["http.status_code"])
			require.Equal(t, "Error", spans[0].StatusCode)
		})
	}
	require.Contains(t, logs.String(), "HTTP handler panic")
	require.NotContains(t, logs.String(), "canary")
	require.NotContains(t, fmt.Sprint(RecentSpans(10)), "canary")
}

func TestStatusRecorderHandlesInformationalResponses(t *testing.T) {
	t.Parallel()
	for _, code := range []int{http.StatusSwitchingProtocols, http.StatusCreated} {
		rec := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
		rec.WriteHeader(http.StatusEarlyHints)
		rec.WriteHeader(code)
		rec.WriteHeader(http.StatusBadRequest)
		require.Equal(t, code, rec.statusCode)
	}
}

type testHTTPTransport func(*http.Request) (*http.Response, error)

func (f testHTTPTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestHTTPTelemetryBoundsUntrustedInputs(t *testing.T) {
	logs := captureHTTP(t)
	handler := HTTPServerMiddleware(http.NewServeMux())
	transportErr := errors.New("canary-transport")
	rt := InstrumentedRoundTripper{
		Transport: testHTTPTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/canary-error" {
				return nil, transportErr
			}
			return &http.Response{StatusCode: 503, Status: "503 canary-status", Body: http.NoBody}, nil
		}),
		LogRequests: true,
	}
	const count = 20
	for i := range count {
		id := fmt.Sprintf("canary-%d", i)
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(id, "/"+id, nil))
		rt.Component = id
		req, err := http.NewRequestWithContext(WithRequestID(t.Context(), id), id, "https://user:canary@"+id+".test/"+id+"?q=canary", nil)
		require.NoError(t, err)
		resp, err := rt.RoundTrip(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/canary-error", nil)
	require.NoError(t, err)
	resp, err := rt.RoundTrip(req)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	require.ErrorIs(t, err, transportErr)
	require.Nil(t, resp)
	spans := RecentSpans(100)
	require.Len(t, spans, count*2+1)
	require.Equal(t, "Error", RecentSpans(1)[0].StatusCode)
	require.NotContains(t, fmt.Sprint(spans), "canary")
	require.NotContains(t, logs.String(), "canary")
	st := getState()
	server := gatherMetric(t, st, "codeplane_http_server_requests_total", map[string]string{
		"method": "other", "route": "unmatched", "status": "404",
	})
	require.Equal(t, float64(count), server.GetCounter().GetValue())
	client := gatherMetric(t, st, "codeplane_http_client_requests_total", map[string]string{
		"component": "other", "method": "other", "host": "other", "status": "503",
	})
	require.Equal(t, float64(count), client.GetCounter().GetValue())
	failed := gatherMetric(t, st, "codeplane_http_client_requests_total", map[string]string{
		"component": "other", "method": "GET", "host": "loopback", "status": "error",
	})
	require.Equal(t, 1.0, failed.GetCounter().GetValue())
}

func TestClientPanicPropagatesWithoutExportingItsContents(t *testing.T) {
	captureHTTP(t)
	recorder := tracetest.NewSpanRecorder()
	getState().tp.RegisterSpanProcessor(recorder)
	rt := InstrumentedRoundTripper{Transport: testHTTPTransport(func(*http.Request) (*http.Response, error) {
		panic("private transport panic")
	})}
	require.PanicsWithValue(t, "private transport panic", func() {
		resp, _ := rt.RoundTrip(httptest.NewRequest(http.MethodGet, "/", nil))
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
	})
	require.Len(t, recorder.Ended(), 1)
	span := recorder.Ended()[0]
	require.NotContains(t, fmt.Sprint(span.Events(), span.Status()), "private transport panic")
	require.Equal(t, codes.Error, span.Status().Code)
}
