package model

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/stretchr/testify/require"
)

type completionWorkspace struct {
	mockWorkspace
	lookedUp, recorded, sent, started []string
}

func (*completionWorkspace) AgentIsReady() bool { return true }

func (*completionWorkspace) PermissionSkipRequests() bool { return false }

func (w *completionWorkspace) FileTrackerLastReadTime(_ context.Context, id, _ string) time.Time {
	w.lookedUp = append(w.lookedUp, id)
	return time.Time{}
}

func (w *completionWorkspace) FileTrackerRecordRead(_ context.Context, id, path string) {
	w.recorded = append(w.recorded, id+":"+path)
}

func (w *completionWorkspace) LSPStart(_ context.Context, path string) {
	w.started = append(w.started, path)
}

func (w *completionWorkspace) AgentRun(_ context.Context, id, _ string, _ ...message.Attachment) error {
	w.sent = append(w.sent, id)
	return nil
}

func TestFileCompletionSessionSwitch(t *testing.T) {
	t.Parallel()
	ui := newShortcutTestUI()
	w := &completionWorkspace{}
	ui.com.Workspace = w
	ui.session = &session.Session{ID: "first"}
	path := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(path, []byte("hello"), 0o600))
	read := ui.insertFileCompletion(path)
	ui.session = &session.Session{ID: "second"}
	ui.Update(read())
	require.Equal(t, []string{"first"}, w.lookedUp)
	require.Empty(t, ui.attachments.List())
}

func TestFileCompletionSend(t *testing.T) {
	t.Parallel()
	ui := newShortcutTestUI()
	w := &completionWorkspace{}
	ui.com.Workspace = w
	ui.session = &session.Session{ID: "first"}
	path := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(path, []byte("contents"), 0o600))
	ui.Update(ui.insertFileCompletion(path)())
	require.Len(t, ui.attachments.List(), 1)
	send := ui.sendMessage("hello", ui.attachments.List()...)
	ui.attachments.Reset()
	ui.session = &session.Session{ID: "second"}
	runSendCommands(t, send)
	require.Equal(t, []string{"first"}, w.sent)
	require.Equal(t, []string{"first:" + path}, w.recorded)
	require.Equal(t, []string{path}, w.started)

	runSendCommands(t, ui.sendMessage("no files"))
	require.Len(t, w.recorded, 1)
	require.Len(t, w.started, 1)
}

func TestFileCompletionDraft(t *testing.T) {
	t.Parallel()
	ui := newShortcutTestUI()
	w := &completionWorkspace{}
	ui.com.Workspace = w
	path := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(path, []byte("draft"), 0o600))

	// Duplicate results before the first send should produce one attachment.
	result := ui.insertFileCompletion(path)()
	ui.Update(result)
	ui.Update(result)
	require.Len(t, ui.attachments.List(), 1)
	require.Empty(t, w.lookedUp)

	ui.attachments.Reset()
	ui.session = &session.Session{ID: "first"}
	runSendCommands(t, ui.sendMessage("removed file", ui.attachments.List()...))
	require.Equal(t, []string{"first"}, w.sent)
	require.Empty(t, w.recorded)
	require.Empty(t, w.started)
}

func runSendCommands(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	result := cmd()
	if batch, ok := result.(tea.BatchMsg); ok {
		for _, sub := range batch {
			require.Nil(t, sub())
		}
		return
	}
	require.Nil(t, result)
}
