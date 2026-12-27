package model

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/crush/internal/workspace"
)

// Only remote workspaces need polling. Local workspaces can read the
// coordinator directly without blocking on the server.
type agentStatusReader interface {
	ReadAgentStatus(ctx context.Context, sessionID string, includeQueue bool) (workspace.AgentStatus, error)
}

func (m *UI) agentStatusReader() agentStatusReader {
	reader, _ := m.com.Workspace.(agentStatusReader)
	return reader
}

type agentStatusTickMsg struct{}

type agentStatusMsg struct {
	sessionID          string
	permissionRevision uint64
	status             workspace.AgentStatus
	err                error
}

func (m *UI) pollAgentStatus() tea.Cmd {
	reader := m.agentStatusReader()
	if reader == nil {
		return nil
	}
	sessionID := m.currentSessionID()
	revision := m.permissionRevision
	includeQueue := m.pillsExpanded && m.focusedPillSection == pillSectionQueue
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		status, err := reader.ReadAgentStatus(ctx, sessionID, includeQueue)
		return agentStatusMsg{sessionID: sessionID, permissionRevision: revision, status: status, err: err}
	}
}

// Only a completed poll schedules the next one, even on failure. This
// bounds concurrent requests and keeps key and animation events independent.
func (m *UI) applyAgentStatus(msg agentStatusMsg) tea.Cmd {
	// A poll started before a local toggle can carry an outdated warning.
	if msg.sessionID != m.currentSessionID() || msg.permissionRevision != m.permissionRevision {
		return m.pollAgentStatus()
	}
	next := tea.Tick(time.Second, func(time.Time) tea.Msg { return agentStatusTickMsg{} })
	if msg.err != nil {
		return next
	}

	if msg.status.SkipRequests != m.remoteStatus.SkipRequests {
		m.setEditorPrompt(msg.status.SkipRequests)
	}
	m.remoteStatus = msg.status
	spinning := msg.status.Busy && m.hasSession() && hasInProgressTodo(m.session.Todos)
	startSpinner := spinning && !m.todoIsSpinning
	spinnerChanged := spinning != m.todoIsSpinning
	m.todoIsSpinning = spinning
	if m.promptQueue != msg.status.QueueSize {
		m.promptQueue = msg.status.QueueSize
		m.updateLayoutAndSize()
	} else if spinnerChanged || m.pillsExpanded {
		m.renderPills()
	}
	if startSpinner {
		return tea.Batch(next, m.todoSpinner.Tick)
	}
	return next
}

// Display helpers use the latest remote snapshot. Explicit actions still
// consult the workspace directly before changing anything.
func (m *UI) displayAgentBusy() bool {
	if m.agentStatusReader() != nil {
		return m.remoteStatus.Busy
	}
	return m.isAgentBusy()
}

func (m *UI) displayAgentReady() bool {
	if m.agentStatusReader() != nil {
		return m.remoteStatus.Ready
	}
	return m.com.Workspace.AgentIsReady()
}

func (m *UI) displaySkipRequests() bool {
	if m.agentStatusReader() != nil {
		return m.remoteStatus.SkipRequests
	}
	return m.com.Workspace.PermissionSkipRequests()
}
