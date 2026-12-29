package dialog

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/commands"
)

func newMCPPicker(t *testing.T) (*Commands, *Overlay, []commands.MCPPrompt) {
	t.Helper()
	prompts := []commands.MCPPrompt{
		{ID: "a:list", ClientID: "a", PromptID: "list"},
		{ID: "a:report", ClientID: "a", PromptID: "report"},
		{ID: "b:report", ClientID: "b", PromptID: "report"},
	}
	c, o := newCommandsOverlay(t)
	c.SetMCPPrompts(prompts)
	drawCommands(o, 96, 30)
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	require.Equal(t, MCPPrompts, c.selected)
	filterCommands(o, "report")
	o.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if c.list.SelectedItem().(*CommandItem).ID() != "mcp_b:report" {
		o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	require.Contains(t, drawCommands(o, 96, 30), "report")
	require.Equal(t, ActionRunMCPPrompt{ClientID: "b", PromptID: "report"}, c.list.SelectedItem().(*CommandItem).Action())
	return c, o, prompts
}

func TestCommandsMCPRefresh(t *testing.T) {
	t.Parallel()

	c, o, prompts := newMCPPicker(t)
	expected := ActionRunMCPPrompt{ClientID: "b", PromptID: "report"}
	for _, items := range [][]commands.MCPPrompt{prompts, {prompts[2], prompts[0], prompts[1]}} {
		c.SetMCPPrompts(items)
		view := drawCommands(o, 48, 16)
		require.Equal(t, "report", c.input.Value())
		require.Equal(t, 5, c.input.Position())
		require.Contains(t, view, "report")
		require.NotContains(t, view, "list")
		require.Equal(t, expected, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
	}
}

func TestCommandsMCPRefreshRemovedSelection(t *testing.T) {
	t.Parallel()

	c, o, prompts := newMCPPicker(t)
	c.SetMCPPrompts(prompts[:2])
	require.Contains(t, drawCommands(o, 48, 16), "report")
	require.Nil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
	o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, ActionRunMCPPrompt{ClientID: "a", PromptID: "report"}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}

func TestCommandsMCPRefreshChangedAction(t *testing.T) {
	t.Parallel()

	c, o, prompts := newMCPPicker(t)
	prompts[2].Arguments = []commands.Argument{{ID: "input", Required: true}}
	c.SetMCPPrompts(prompts)
	require.Contains(t, drawCommands(o, 48, 16), "report")
	require.Nil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}

func TestCommandsMCPRefreshEmpty(t *testing.T) {
	t.Parallel()

	c, o, _ := newMCPPicker(t)
	c.SetMCPPrompts(nil)
	require.Equal(t, SystemCommands, c.selected)
	require.Empty(t, c.input.Value())
	require.Contains(t, drawCommands(o, 48, 16), "New Session")
	require.Nil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
	o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, ActionNewSession{}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}
