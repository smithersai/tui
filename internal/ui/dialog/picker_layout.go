package dialog

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

type pickerLayout struct {
	tooSmall bool
}

// Reserve one visible result between the filter and the help line.
func (p *pickerLayout) fits(scr uv.Screen, area uv.Rectangle) bool {
	p.tooSmall = area.Dx() < 24 || area.Dy() < 9
	if p.tooSmall && area.Dx() > 0 && area.Dy() > 0 {
		hint := "Resize to 24×9"
		if ansi.StringWidth(hint) > area.Dx() {
			hint = "Resize"
		}
		DrawCenter(scr, area, ansi.Truncate(hint, area.Dx(), ""))
	}
	return !p.tooSmall
}

// Let Escape and background refreshes through while the choices are hidden.
func (p pickerLayout) blocks(msg tea.Msg) bool {
	if !p.tooSmall {
		return false
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return !key.Matches(msg, CloseKey)
	case tea.PasteMsg:
		return true
	}
	return false
}

// Keep the title and active tab on one row even when the other tabs do not fit.
func (rc *RenderContext) compactPickerTitle(short, active string) {
	available := rc.Width - rc.ViewStyle.GetHorizontalFrameSize() - rc.TitleStyle.GetHorizontalFrameSize()
	if ansi.StringWidth(rc.Title+rc.TitleInfo) <= available {
		return
	}
	rc.Title = short
	if active != "" {
		rc.TitleInfo = rc.Styles.RadioOn.Padding(0, 1).Render() + rc.Styles.HalfMuted.Render(active)
	}
}

// Use the same clipped text for the field and the hardware cursor. Bubbles
// tracks the cursor in runes and keeps its previous scroll offset on resize.
func pickerWindow(input textinput.Model) textinput.Model {
	pos := input.Position()
	width := input.Width()
	if width > 0 && ansi.StringWidth(input.Value()) > width {
		value := []rune(input.Value())
		before, after := string(value[:pos]), string(value[pos:])
		// Keep the character under the cursor visible when moving left.
		limit := width
		if after != "" {
			_, cells := ansi.FirstGraphemeCluster(after, ansi.GraphemeWidth)
			limit -= cells
		}
		for excess := ansi.StringWidth(before) - limit; excess > 0 && before != ""; {
			cluster, cells := ansi.FirstGraphemeCluster(before, ansi.GraphemeWidth)
			before = strings.TrimPrefix(before, cluster)
			excess -= cells
		}
		pos = len([]rune(before))
		input.SetValue(ansi.Truncate(before+after, width, ""))
	}
	input.SetCursor(pos)
	return input
}

func pickerCaret(input textinput.Model) *tea.Cursor {
	field := pickerWindow(input)
	cur := field.Cursor()
	if cur != nil {
		before := []rune(field.Value())[:field.Position()]
		cur.X = ansi.StringWidth(field.Prompt) + ansi.StringWidth(string(before))
	}
	return cur
}

// Leave a cell for the cursor after the last character.
func setPickerInputWidth(input *textinput.Model, width int) {
	input.SetWidth(max(1, width-ansi.StringWidth(input.Prompt)-1))
}
