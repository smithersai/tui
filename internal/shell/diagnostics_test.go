package shell

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"testing"

	"github.com/charmbracelet/crush/internal/observability"
	"github.com/stretchr/testify/require"
)

type diagnosticLog struct{ bytes.Buffer }

func (l *diagnosticLog) InfoPersist(message string, args ...any) {
	fmt.Fprint(l, message, args)
}

func TestCommandDiagnosticsOmitInputsAndOutput(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(previous)
		require.NoError(t, observability.Shutdown(context.Background()))
	})
	var logs bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	require.NoError(t, observability.Configure(t.Context(), observability.Config{TraceSampleRatio: 1}))
	persistent := &diagnosticLog{}
	dir := t.TempDir()
	s := NewShell(&Options{WorkingDir: dir, Logger: persistent})
	out, _, err := s.Exec(t.Context(), "echo private-marker")
	require.NoError(t, err)
	require.Contains(t, out, "private-marker")
	_, _, err = s.Exec(t.Context(), "echo 'private-marker")
	require.Error(t, err)
	for _, recorded := range []string{logs.String(), persistent.String(), fmt.Sprint(observability.RecentSpans(4))} {
		require.Contains(t, recorded, "command_length")
		require.NotContains(t, recorded, "private-marker")
		require.NotContains(t, recorded, dir)
	}
}
