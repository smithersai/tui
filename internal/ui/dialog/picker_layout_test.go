package dialog

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/commands"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
)

func pickerScreen(o *Overlay, w, h int) (string, *tea.Cursor) {
	scr := uv.NewScreenBuffer(w, h)
	cur := o.Draw(scr, scr.Bounds())
	return ansi.Strip(scr.Render()), cur
}

func requirePickerCaret(t *testing.T, o *Overlay, w, h int, prefix string) {
	t.Helper()
	view, cur := pickerScreen(o, w, h)
	require.NotNil(t, cur)
	for y, line := range strings.Split(view, "\n") {
		if before, _, ok := strings.Cut(line, prefix); ok {
			require.Equal(t, y, cur.Y, view)
			require.Equal(t, ansi.StringWidth(before+prefix), cur.X, view)
			return
		}
	}
	t.Fatalf("missing %q in %s", prefix, view)
}

func TestPickerFieldLayout(t *testing.T) {
	t.Parallel()
	for _, width := range []int{24, 60} {
		for _, query := range []string{"A", "東京", "🚀"} {
			t.Run(fmt.Sprintf("%d/%s", width, query), func(t *testing.T) {
				t.Parallel()
				_, o := newCommandsOverlay(t, commands.CustomCommand{ID: "example", Name: "A東京🚀"})
				o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
				o.Update(tea.PasteMsg{Content: query})
				requirePickerCaret(t, o, width, 12, "> "+query)
				require.IsType(t, ActionRunCustomCommand{}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
				o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
				pickerScreen(o, width, 12)
				require.Equal(t, ActionOpenDialog{DialogID: SessionsID}, o.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}))
			})
		}
	}
}

func TestPickerScrollAndResize(t *testing.T) {
	t.Parallel()
	c, o := newCommandsOverlay(t)
	text := "日本語abcdefghi東京"
	pickerScreen(o, 60, 16)
	o.Update(tea.PasteMsg{Content: text})
	requirePickerCaret(t, o, 24, 12, "東京")
	o.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	requirePickerCaret(t, o, 24, 12, "東")
	requirePickerCaret(t, o, 60, 16, "> 日本語abcdefghi東")
	require.Equal(t, text, c.input.Value())
}

func TestPickerTinyViewport(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{8, 7}, {24, 8}, {12, 12}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()
			_, o := newCommandsOverlay(t)
			pickerScreen(o, 60, 16)
			filterCommands(o, "jjhub")
			o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
			view, cur := pickerScreen(o, size[0], size[1])
			require.Nil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
			require.Nil(t, o.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl}))
			require.Nil(t, cur)
			require.Contains(t, view, "Resize")
			require.IsType(t, ActionClose{}, o.Update(tea.KeyPressMsg{Code: tea.KeyEsc}))
			view, _ = pickerScreen(o, 24, 9)
			require.Contains(t, view, "JJHub Issues")
			require.Equal(t, ActionNavigate{View: "issues"}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
		})
	}
}

func TestPickerNarrowModelsAndSessions(t *testing.T) {
	t.Parallel()
	_, models := newModelPicker(t, "id12")
	models.Update(tea.PasteMsg{Content: "12"})
	requirePickerCaret(t, models, 24, 12, "> 12")
	view, _ := pickerScreen(models, 24, 12)
	require.Contains(t, view, "Model 12")
	pickerScreen(models, 8, 7)
	require.Nil(t, models.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))

	st := styles.DefaultStyles()
	w := &sessionPickerWorkspace{rows: []session.Session{{ID: "one", Title: "東京"}}}
	s, err := NewSessions(&common.Common{Styles: &st, Workspace: w}, "one")
	require.NoError(t, err)
	o := NewOverlay(&st, s)
	o.Update(tea.PasteMsg{Content: "東"})
	requirePickerCaret(t, o, 24, 12, "> 東")
	o.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	view, _ = pickerScreen(o, 24, 12)
	require.Contains(t, view, "東京")
	pickerScreen(o, 8, 7)
	require.Nil(t, o.Update(tea.KeyPressMsg{Code: 'y', Text: "y"}))
	require.Equal(t, sessionsModeDeleting, s.sessionsMode)
}
