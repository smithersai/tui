package dialog

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/catwalk/pkg/catwalk"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/csync"
	"github.com/charmbracelet/crush/internal/session"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
)

func pickerView(o *Overlay) string {
	scr := uv.NewScreenBuffer(48, 16)
	o.Draw(scr, scr.Bounds())
	return ansi.Strip(scr.Render())
}

func TestPickerCommandInput(t *testing.T) {
	t.Parallel()

	c, o := newCommandsOverlay(t)
	pickerView(o)
	filterCommands(o, "jjhub")
	o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	require.Equal(t, ActionNavigate{View: "issues"}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))

	o.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Contains(t, pickerView(o), "JJHub Issues")
	assert.Equal(t, 4, c.input.Position())
	assert.Equal(t, ActionNavigate{View: "issues"}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))

	o.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	o.Update(tea.PasteMsg{Content: " Status"})
	assert.Contains(t, pickerView(o), "jjhub Status")
	assert.Equal(t, ActionNavigate{View: "status"}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
	o.Update(tea.PasteMsg{Content: "zzz"})
	assert.Nil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}

func TestPickerMissingSelection(t *testing.T) {
	t.Parallel()

	c, o, _ := newMCPPicker(t)
	c.SetMCPPrompts(nil)
	require.Contains(t, pickerView(o), "New Session")
	o.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	o.Update(tea.PasteMsg{})
	require.Nil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}

func TestPickerSessionInput(t *testing.T) {
	t.Parallel()

	st := styles.DefaultStyles()
	w := &sessionPickerWorkspace{rows: []session.Session{{ID: "a", Title: "Alpha"}, {ID: "b", Title: "Beta"}}}
	s, err := NewSessions(&common.Common{Styles: &st, Workspace: w}, "b")
	require.NoError(t, err)
	o := NewOverlay(&st, s)
	pickerView(o)
	o.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Contains(t, pickerView(o), "Beta")
	assert.Equal(t, ActionSelectSession{Session: w.rows[1]}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
	o.Update(tea.PasteMsg{Content: "Alp"})
	assert.NotContains(t, pickerView(o), "Beta")
	assert.Equal(t, ActionSelectSession{Session: w.rows[0]}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))

	o.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	pickerView(o)
	o.Update(tea.PasteMsg{Content: "Renamed"})
	assert.Contains(t, pickerView(o), "Renamed")
	assert.Equal(t, "Alp", s.input.Value())
	o.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	pickerView(o)
	o.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	pickerView(o)
	require.Nil(t, o.Update(tea.PasteMsg{Content: "y"}))
	require.Contains(t, pickerView(o), "Delete this session?")
	require.Equal(t, "Alp", s.input.Value())
}

func TestPickerModelInput(t *testing.T) {
	t.Parallel()

	_, o := newModelPicker(t, "id12")
	pickerView(o)
	o.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Contains(t, pickerView(o), "Model 12")
	assert.Equal(t, "id12", o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}).(ActionSelectModel).Model.Model)
	o.Update(tea.PasteMsg{Content: "03"})
	assert.Contains(t, pickerView(o), "Model 03")
	assert.Equal(t, "id03", o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}).(ActionSelectModel).Model.Model)
}

func TestPickerReasoningInput(t *testing.T) {
	t.Parallel()

	st := styles.DefaultStyles()
	cfg := &config.Config{
		Agents: map[string]config.Agent{config.AgentCoder: {Model: config.SelectedModelTypeLarge}},
		Models: map[config.SelectedModelType]config.SelectedModel{config.SelectedModelTypeLarge: {Provider: "sample", Model: "example", ReasoningEffort: "high"}},
		Providers: csync.NewMapFrom(map[string]config.ProviderConfig{
			"sample": {Models: []catwalk.Model{{ID: "example", ReasoningLevels: []string{"low", "medium", "high"}}}},
		}),
	}
	r, err := NewReasoning(&common.Common{Styles: &st, Workspace: &commandTestWorkspace{cfg: cfg}})
	require.NoError(t, err)
	o := NewOverlay(&st, r)
	pickerView(o)
	o.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Contains(t, pickerView(o), "High")
	assert.Equal(t, ActionSelectReasoningEffort{Effort: "high"}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
	o.Update(tea.PasteMsg{Content: "med"})
	assert.NotContains(t, pickerView(o), "High")
	assert.Equal(t, ActionSelectReasoningEffort{Effort: "medium"}, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}
