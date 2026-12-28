package observability

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
)

func TestConfigureHonorsRootTraceSampleRatio(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ratio   float64
		sampled bool
	}{
		{"disabled", 0, false},
		{"full", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(func() { require.NoError(t, Shutdown(context.Background())) })
			require.NoError(t, Configure(t.Context(), Config{TraceSampleRatio: tc.ratio}))
			_, span := StartSpan(t.Context(), "root")
			span.End()
			require.Equal(t, tc.ratio, Snapshot()["trace_sample_ratio"])
			require.Equal(t, tc.sampled, span.SpanContext().IsSampled())
			if tc.sampled {
				require.Len(t, RecentSpans(1), 1)
			} else {
				require.Empty(t, RecentSpans(1))
			}
		})
	}
}

func TestShutdownPreservesAppShutdownResult(t *testing.T) {
	for _, result := range []string{"ok", "partial_failure"} {
		t.Run(result, func(t *testing.T) {
			require.NoError(t, Configure(t.Context(), Config{}))
			st := getState()
			RecordAppShutdown(result)
			require.NoError(t, Shutdown(t.Context()))

			families, err := st.metrics.registry.Gather()
			require.NoError(t, err)
			for _, family := range families {
				if family.GetName() == "codeplane_app_shutdowns_total" {
					require.Len(t, family.Metric, 1)
					require.True(t, metricLabelsMatch(family.Metric[0].Label, map[string]string{"result": result}))
					require.Equal(t, 1.0, family.Metric[0].GetCounter().GetValue())
					return
				}
			}
			t.Fatal("missing app shutdown metric")
		})
	}
}

func TestConfigureDebugServerBindFailureAndRetry(t *testing.T) {
	occupied, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, occupied.Close()) })
	t.Cleanup(func() { require.NoError(t, Shutdown(context.Background())) })

	before := otel.GetTracerProvider()
	propagator := otel.GetTextMapPropagator()
	cfg := Config{EnableHTTPServer: true, DebugServerAddr: occupied.Addr().String()}
	err = Configure(t.Context(), cfg)
	require.ErrorContains(t, err, cfg.DebugServerAddr)
	require.Nil(t, getState())
	require.Same(t, before, otel.GetTracerProvider())
	require.Equal(t, propagator, otel.GetTextMapPropagator())

	cfg.DebugServerAddr = "127.0.0.1:0"
	require.NoError(t, Configure(t.Context(), cfg))
	addr := Snapshot()["debug_server_addr"].(string)
	client := http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/debug/observability", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}
