package model

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/client"
	"github.com/charmbracelet/crush/internal/proto"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/ui/anim"
	"github.com/charmbracelet/crush/internal/ui/dialog"
	"github.com/charmbracelet/crush/internal/workspace"
	"github.com/stretchr/testify/require"
)

func TestRemoteAgentStatusDisplay(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32
	var idle atomic.Bool
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/v1/workspaces/ws/agent":
			fmt.Fprintf(w, `{"is_ready":true,"is_busy":%t,"model":{"id":"selected"}}`, !idle.Load())
		case "/v1/workspaces/ws/permissions/skip":
			fmt.Fprint(w, `{"skip":false}`)
		case "/v1/workspaces/ws/agent/sessions/chat/prompts/queued":
			fmt.Fprint(w, "1")
		case "/v1/workspaces/ws/agent/sessions/chat/prompts/list":
			fmt.Fprint(w, `["queued text"]`)
		default:
			t.Errorf("unexpected request to %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetHTTP1(true)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	defer server.Close()

	c, err := client.NewClient(t.TempDir(), "tcp", server.Listener.Addr().String())
	require.NoError(t, err)
	ui := newShortcutTestUI()
	ui.com.Workspace = workspace.NewClientWorkspace(c, proto.Workspace{ID: "ws"})
	ui.session = &session.Session{ID: "chat"}
	ui.workingPlaceholder = "working"

	_, poll := ui.Update(agentStatusTickMsg{})
	require.NotNil(t, poll)
	require.Zero(t, requests.Load())
	_, next := ui.Update(poll())
	require.NotNil(t, next)
	require.Equal(t, int32(3), requests.Load())
	require.Equal(t, 1, ui.promptQueue)
	require.Equal(t, "working", ui.textarea.Placeholder)
	require.Equal(t, "selected", ui.selectedLargeModel().CatwalkCfg.ID)

	ui.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	require.Equal(t, "x", ui.textarea.Value())
	ui.Update(anim.StepMsg{ID: "chat"})
	assertHasHelpBinding(t, ui.ShortHelp(), "esc", "clear queue")
	assertHasHelpBinding(t, ui.FullHelp()[0], "esc", "clear queue")
	ui.togglePillsExpanded()
	require.Equal(t, int32(3), requests.Load())

	ui.Update(ui.pollAgentStatus()())
	ui.renderPills()
	require.Contains(t, ui.pillsView, "queued text")
	require.Equal(t, int32(6), requests.Load())

	// Explicit actions consult current server state even before the next poll.
	idle.Store(true)
	require.True(t, ui.displayAgentBusy())
	require.False(t, ui.isAgentBusy())
	before := requests.Load()
	ui.Update(ui.pollAgentStatus()())
	require.Equal(t, before+2, requests.Load())
	require.False(t, ui.displayAgentBusy())
	require.Zero(t, ui.promptQueue)
	require.Empty(t, ui.pillsView)
}

type delayedStatusWorkspace struct {
	workspace.Workspace
}

func (delayedStatusWorkspace) ReadAgentStatus(ctx context.Context, sessionID string, includeQueue bool) (workspace.AgentStatus, error) {
	return workspace.AgentStatus{Ready: true, Busy: true, QueueSize: 2}, nil
}

func TestRemoteAgentStatusSessionChange(t *testing.T) {
	t.Parallel()

	ui := newShortcutTestUI()
	require.Nil(t, ui.pollAgentStatus(), "local workspaces should not poll")
	ui.com.Workspace = delayedStatusWorkspace{}
	ui.session = &session.Session{ID: "old"}
	poll := ui.pollAgentStatus()
	ui.session = &session.Session{ID: "current"}

	// The command must use the session captured when it was scheduled.
	stale := poll().(agentStatusMsg)
	require.Equal(t, "old", stale.sessionID)
	_, retry := ui.Update(stale)
	require.Zero(t, ui.promptQueue)
	require.False(t, ui.displayAgentBusy())
	require.NotNil(t, retry)
	ui.Update(retry())
	require.Equal(t, 2, ui.promptQueue)

	// Transient errors leave the last valid snapshot intact and re-arm polling.
	_, next := ui.Update(agentStatusMsg{sessionID: "current", err: context.DeadlineExceeded})
	require.NotNil(t, next)
	require.Equal(t, 2, ui.promptQueue)
}

type permissionStatusWorkspace struct {
	workspace.Workspace
	skip bool
}

func (w *permissionStatusWorkspace) PermissionSkipRequests() bool        { return w.skip }
func (w *permissionStatusWorkspace) PermissionSetSkipRequests(skip bool) { w.skip = skip }
func (w *permissionStatusWorkspace) ReadAgentStatus(context.Context, string, bool) (workspace.AgentStatus, error) {
	return workspace.AgentStatus{Ready: true, SkipRequests: w.skip}, nil
}

type togglePermissionDialog struct{ dialog.Dialog }

func (togglePermissionDialog) ID() string                      { return dialog.CommandsID }
func (togglePermissionDialog) HandleMsg(tea.Msg) dialog.Action { return dialog.ActionToggleYoloMode{} }

func TestRemoteAgentStatusPermissionChange(t *testing.T) {
	t.Parallel()
	ui := newShortcutTestUI()
	w := &permissionStatusWorkspace{}
	ui.com.Workspace = w
	ui.setEditorPrompt(false)

	stale := ui.pollAgentStatus()()
	ui.dialog.OpenDialog(togglePermissionDialog{})
	ui.handleDialogMsg(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.True(t, w.skip)
	_, retry := ui.Update(stale)
	require.True(t, ui.displaySkipRequests(), "an older poll must not hide the warning after a toggle")
	require.Equal(t, "Yolo mode!", ui.textarea.Placeholder)
	require.NotNil(t, retry)
	ui.Update(retry())
	require.True(t, ui.displaySkipRequests())

	// A later change from a different client must update the prompt too.
	w.skip = false
	ui.Update(ui.pollAgentStatus()())
	require.False(t, ui.displaySkipRequests())
	require.Contains(t, ui.textarea.View(), ">")
}
