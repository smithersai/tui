package dialog

import (
	"context"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/crush/internal/workspace"
)

type sessionPickerWorkspace struct {
	workspace.Workspace
	rows    []session.Session
	deleted string
}

func (w *sessionPickerWorkspace) ListSessions(context.Context) ([]session.Session, error) {
	return w.rows, nil
}

func (*sessionPickerWorkspace) AgentIsReady() bool { return false }

func (w *sessionPickerWorkspace) DeleteSession(_ context.Context, id string) error {
	w.deleted = id
	return nil
}

func TestSessionSelectionAfterResize(t *testing.T) {
	t.Parallel()

	w := &sessionPickerWorkspace{}
	for i := range 20 {
		w.rows = append(w.rows, session.Session{ID: fmt.Sprintf("id%02d", i), Title: fmt.Sprintf("Record %02d", i)})
	}
	st := styles.DefaultStyles()
	s, err := NewSessions(&common.Common{Styles: &st, Workspace: w}, w.rows[0].ID)
	require.NoError(t, err)
	overlay := NewOverlay(&st, s)
	draw := func(width, height int) string {
		scr := uv.NewScreenBuffer(width, height)
		overlay.Draw(scr, scr.Bounds())
		return ansi.Strip(scr.Render())
	}
	target := w.rows[10]
	draw(96, 32)
	for range 10 {
		overlay.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	require.Contains(t, draw(96, 32), target.Title)
	require.Contains(t, draw(48, 15), target.Title)
	require.Equal(t, ActionSelectSession{Session: target}, overlay.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))

	overlay.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	confirmation := draw(32, 12)
	require.Contains(t, confirmation, "Delete this session?")
	require.Contains(t, confirmation, target.Title)
	require.True(t, s.selectedSessionItem().focused)
	action := overlay.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	require.IsType(t, ActionCmd{}, action)
	require.Nil(t, action.(ActionCmd).Cmd())
	require.Equal(t, target.ID, w.deleted)
}

func TestSessionActionsWithoutSelection(t *testing.T) {
	t.Parallel()

	st := styles.DefaultStyles()
	w := &sessionPickerWorkspace{rows: []session.Session{{ID: "id", Title: "Example"}}}
	s, err := NewSessions(&common.Common{Styles: &st, Workspace: w}, "id")
	require.NoError(t, err)
	overlay := NewOverlay(&st, s)
	overlay.Update(tea.KeyPressMsg{Code: 'z', Text: "z"})
	require.Nil(t, s.selectedSessionItem())
	for _, key := range []rune{'x', 'r'} {
		require.Nil(t, overlay.Update(tea.KeyPressMsg{Code: key, Mod: tea.ModCtrl}))
		require.Equal(t, sessionsModeNormal, s.sessionsMode)
	}
	require.Empty(t, w.deleted)
}
