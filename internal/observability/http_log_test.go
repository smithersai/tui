package observability

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestHTTPServerControllerCorrelation(t *testing.T) {
	captureHTTP(t)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	const pattern = "GET /v1/workspaces/{id}/sessions/{sid}"
	mux := http.NewServeMux()
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		ctx, span := StartSpan(r.Context(), "test.stream")
		defer span.End()
		ctx = WithHTTPRouteIDs(ctx, r)
		ctx = WithTool(ctx, "canary-tool", "canary-call")
		LogHTTPServer(r.WithContext(ctx), logger, slog.LevelError, "Stream failed", slog.Int("status", 500))
		w.WriteHeader(http.StatusInternalServerError)
	})
	handler := HTTPServerMiddleware(mux)
	request, workspace, session := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, ids := range [][3]string{{request, workspace, session}, {"canary-request", "canary-workspace", "canary-session"}} {
		req := httptest.NewRequest(http.MethodGet, "/v1/workspaces/"+ids[1]+"/sessions/"+ids[2]+"?q=canary", nil)
		req.Header.Set("X-Request-ID", ids[0])
		req.RemoteAddr = "canary-address"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, ids[0], rec.Header().Get("X-Request-ID"))
	}
	for _, value := range []string{request, workspace, session, pattern, `"trace_id"`, `"span_id"`, `"status":500`} {
		require.Contains(t, logs.String(), value)
	}
	require.NotContains(t, logs.String(), "canary")
	spans := RecentSpans(4)
	require.Len(t, spans, 4)
	require.NotContains(t, fmt.Sprint(spans), "canary")
}

func TestHTTPServerControllerUnmatchedRequest(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	req := httptest.NewRequest("canary-method", "/canary-path", nil)
	LogHTTPServer(req, logger, slog.LevelError, "Request failed")
	require.Contains(t, logs.String(), `"method":"other"`)
	require.Contains(t, logs.String(), `"route":"unmatched"`)
	require.NotContains(t, logs.String(), "canary")
}
