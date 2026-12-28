package server

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/charmbracelet/crush/internal/backend"
	"github.com/charmbracelet/crush/internal/observability"
	"github.com/stretchr/testify/require"
)

func TestControllerLogsOmitRequestAndErrorDetails(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	s := &Server{}
	s.SetLogger(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	c := &controllerV1{server: s}
	ctx := observability.WithRequestID(t.Context(), "canary-request")
	ctx = observability.WithComponent(ctx, "canary-component")
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/control?q=canary-query", strings.NewReader(`{"command":"canary-command"}`))
	req.RemoteAddr = "canary-address"
	req.Pattern = "POST /v1/control"
	rec := httptest.NewRecorder()
	c.handlePostControl(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"message":"unknown command"}`, rec.Body.String())
	require.Contains(t, logs.String(), "Unknown command")

	err := fmt.Errorf("canary-backend: %w", backend.ErrWorkspaceNotFound)
	rec = httptest.NewRecorder()
	c.handleError(rec, req, err)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.JSONEq(t, `{"message":"canary-backend: workspace not found"}`, rec.Body.String())
	require.Contains(t, logs.String(), `"status":404`)
	require.Contains(t, logs.String(), `"route":"POST /v1/control"`)

	s.logDebug(req, "Stopping event stream")
	require.Contains(t, logs.String(), "Stopping event stream")
	require.NotContains(t, logs.String(), "canary")
}
