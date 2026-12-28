package observability_test

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/observability"
	"github.com/charmbracelet/crush/internal/permission"
	"github.com/charmbracelet/crush/internal/pubsub"
)

func startMetrics(t *testing.T) {
	t.Helper()
	require.NoError(t, observability.Configure(t.Context(), observability.Config{
		EnableHTTPServer: true,
		DebugServerAddr:  "127.0.0.1:0",
	}))
	t.Cleanup(func() { require.NoError(t, observability.Shutdown(context.Background())) })
}

func checkMetrics(t *testing.T, samples ...string) {
	t.Helper()
	addr := observability.Snapshot()["debug_server_addr"].(string)
	client := http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/metrics", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	for _, sample := range samples {
		require.Contains(t, string(body), "\n"+sample+"\n")
	}
}

func TestSubscribersAcrossBrokers(t *testing.T) {
	startMetrics(t)
	first := pubsub.NewNamedBroker[int]("shared")
	second := pubsub.NewNamedBroker[int]("shared")
	defer first.Shutdown()
	defer second.Shutdown()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sub := first.Subscribe(ctx)
	first.Subscribe(t.Context())
	second.Subscribe(t.Context())
	checkMetrics(t, `codeplane_pubsub_subscribers{broker="shared"} 3`)

	cancel()
	select {
	case _, ok := <-sub:
		require.False(t, ok)
	case <-time.After(3 * time.Second):
		t.Fatal("subscriber stayed open after cancellation")
	}
	checkMetrics(t, `codeplane_pubsub_subscribers{broker="shared"} 2`)

	require.NoError(t, observability.Shutdown(t.Context()))
	startMetrics(t)
	first.Shutdown()
	first.Shutdown()
	checkMetrics(t, `codeplane_pubsub_subscribers{broker="shared"} 1`)
	second.Shutdown()
	checkMetrics(t, `codeplane_pubsub_subscribers{broker="shared"} 0`)
}

func TestPermissionsAcrossWorkspaces(t *testing.T) {
	startMetrics(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	request := func(ctx context.Context, service permission.Service) (permission.PermissionRequest, <-chan error) {
		t.Helper()
		events := service.Subscribe(ctx)
		done := make(chan error, 1)
		go func() {
			_, err := service.Request(ctx, permission.CreatePermissionRequest{ToolName: "bash"})
			done <- err
		}()
		event, ok := <-events
		require.True(t, ok)
		return event.Payload, done
	}

	first := permission.NewPermissionService(t.TempDir(), false, nil)
	second := permission.NewPermissionService(t.TempDir(), false, nil)
	pending, granted := request(ctx, first)
	_, canceled := request(ctx, second)
	checkMetrics(t, "codeplane_permission_backlog 2", "codeplane_permission_active_requests 2")

	require.NoError(t, observability.Shutdown(t.Context()))
	startMetrics(t)
	first.Grant(pending)
	require.NoError(t, <-granted)
	checkMetrics(t, "codeplane_permission_backlog 1", "codeplane_permission_active_requests 1")

	cancel()
	require.ErrorIs(t, <-canceled, context.Canceled)
	checkMetrics(t, "codeplane_permission_backlog 0", "codeplane_permission_active_requests 0")
}
