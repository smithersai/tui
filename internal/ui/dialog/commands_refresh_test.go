package dialog

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/commands"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
)

func newCommandsOverlay(t *testing.T, custom ...commands.CustomCommand) (*Commands, *Overlay) {
	t.Helper()
	st := styles.DefaultStyles()
	com := &common.Common{Styles: &st, Workspace: &commandTestWorkspace{cfg: &config.Config{}}}
	c, err := NewCommands(com, "", false, false, false, custom, nil)
	require.NoError(t, err)
	return c, NewOverlay(&st, c)
}

func drawCommands(o *Overlay, width, height int) string {
	scr := uv.NewScreenBuffer(width, height)
	o.Draw(scr, uv.Rect(0, 0, width, height))
	return ansi.Strip(scr.Render())
}

func filterCommands(o *Overlay, query string) {
	for _, ch := range query {
		o.Update(tea.KeyPressMsg{Code: ch, Text: string(ch)})
	}
}

func TestCommandsRefresh(t *testing.T) {
	t.Parallel()
	for _, size := range []struct{ w, h int }{{48, 16}, {96, 30}} {
		for _, event := range []string{"resize", "availability"} {
			t.Run(fmt.Sprintf("%dx%d/%s", size.w, size.h, event), func(t *testing.T) {
				t.Parallel()

				c, o := newCommandsOverlay(t)
				w := size.w
				drawCommands(o, w, size.h)
				filterCommands(o, "jjhub")
				o.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
				o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
				require.Contains(t, drawCommands(o, w, size.h), "JJHub Issues")
				require.Equal(t, "jjhub_issues", c.list.SelectedItem().(*CommandItem).ID())
				require.Equal(t, 4, c.input.Position())

				if event == "resize" {
					w++
				} else {
					o.Update(dockerMCPAvailabilityCheckedMsg{available: false})
				}
				view := drawCommands(o, w, size.h)
				require.Equal(t, ActionNavigate{View: "issues"}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
				require.Contains(t, view, "jjhub")
				require.Contains(t, view, "JJHub Issues")
				require.Equal(t, 4, c.input.Position())
			})
		}
	}
}

func selectSystemCommand(t *testing.T, c *Commands, o *Overlay, action Action) {
	t.Helper()
	for range c.list.Len() {
		if c.list.SelectedItem().(*CommandItem).Action() == action {
			return
		}
		o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	t.Fatalf("command %T not found", action)
}

func TestCommandsRefreshMovedSelection(t *testing.T) {
	t.Parallel()
	c, o := newCommandsOverlay(t)
	drawCommands(o, sidebarCompactModeBreakpoint-1, 30)
	// Both Agents entries share an ID but dispatch different actions.
	selectSystemCommand(t, c, o, ActionOpenAgentsView{})
	before := c.list.Selected()
	view := drawCommands(o, sidebarCompactModeBreakpoint, 16)
	require.Equal(t, before+1, c.list.Selected())
	require.Contains(t, view, "Agents")
	require.Equal(t, ActionOpenAgentsView{}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}

func TestCommandsRefreshRemovedSelection(t *testing.T) {
	t.Parallel()
	c, o := newCommandsOverlay(t)
	drawCommands(o, sidebarCompactModeBreakpoint, 16)
	filterCommands(o, "toggle")
	selectSystemCommand(t, c, o, ActionToggleNavSidebar{})
	view := drawCommands(o, sidebarCompactModeBreakpoint-1, 16)
	require.Contains(t, view, "toggle")
	require.Contains(t, view, "Toggle Help")
	require.NotContains(t, view, "Toggle Tabs Sidebar")
	require.Nil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
	o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.NotNil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}

func TestCommandsTabResetsFilter(t *testing.T) {
	t.Parallel()
	c, o := newCommandsOverlay(t, commands.CustomCommand{ID: "test", Name: "Test"})
	drawCommands(o, 96, 30)
	filterCommands(o, "jjhub")
	o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	require.Equal(t, UserCommands, c.selected)
	require.Empty(t, c.input.Value())
	require.Contains(t, drawCommands(o, 96, 30), "Test")
	filterCommands(o, "test")
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	require.Equal(t, SystemCommands, c.selected)
	require.Empty(t, c.input.Value())
	require.Equal(t, ActionNewSession{}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}
