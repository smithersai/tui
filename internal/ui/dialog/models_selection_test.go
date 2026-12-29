package dialog

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/catwalk/pkg/catwalk"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/csync"
	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/styles"
)

func newModelPicker(t *testing.T, current string) (*Models, *Overlay) {
	t.Helper()
	provider := config.ProviderConfig{ID: "sample", Name: "Sample"}
	for i := range 20 {
		provider.Models = append(provider.Models, catwalk.Model{ID: fmt.Sprintf("id%02d", i), Name: fmt.Sprintf("Model %02d", i)})
	}
	cfg := &config.Config{
		Options:   &config.Options{DisableDefaultProviders: true, DisableProviderAutoUpdate: true},
		Providers: csync.NewMapFrom(map[string]config.ProviderConfig{provider.ID: provider}),
		Models: map[config.SelectedModelType]config.SelectedModel{
			config.SelectedModelTypeLarge: {Provider: provider.ID, Model: current},
			config.SelectedModelTypeSmall: {Provider: provider.ID, Model: "id07"},
		},
		RecentModels: map[config.SelectedModelType][]config.SelectedModel{
			config.SelectedModelTypeLarge: {{Provider: provider.ID, Model: "id00"}},
		},
	}
	st := styles.DefaultStyles()
	m, err := NewModels(&common.Common{Styles: &st, Workspace: &commandTestWorkspace{cfg: cfg}}, false)
	require.NoError(t, err)
	return m, NewOverlay(&st, m)
}

func drawModelPicker(o *Overlay, w, h int) string {
	scr := uv.NewScreenBuffer(w, h)
	o.Draw(scr, scr.Bounds())
	return ansi.Strip(scr.Render())
}

func TestModelPickerConfiguredSelection(t *testing.T) {
	t.Parallel()

	m, o := newModelPicker(t, "id12")
	view := drawModelPicker(o, 72, 16)
	action := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, ActionSelectModel{}, action)
	require.Equal(t, "id12", action.(ActionSelectModel).Model.Model)
	require.Contains(t, view, "Model 12")
	require.True(t, m.list.SelectedItemInView())
}

func TestModelPickerResize(t *testing.T) {
	t.Parallel()

	m, o := newModelPicker(t, "id00")
	drawModelPicker(o, 96, 32)
	require.Equal(t, 1, m.list.Selected(), "prefer the first matching recent row")
	for range 11 {
		o.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	require.Contains(t, drawModelPicker(o, 96, 32), "Model 10")
	require.Contains(t, drawModelPicker(o, 48, 15), "Model 10")
	require.True(t, m.list.SelectedItemInView())
	action := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, ActionSelectModel{}, action)
	require.Equal(t, "id10", action.(ActionSelectModel).Model.Model)
}

func TestModelPickerFilteredTab(t *testing.T) {
	t.Parallel()

	_, o := newModelPicker(t, "id00")
	drawModelPicker(o, 72, 16)
	for _, ch := range "03" {
		o.Update(tea.KeyPressMsg{Code: ch, Text: string(ch)})
	}
	drawModelPicker(o, 72, 16)
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	require.Contains(t, drawModelPicker(o, 72, 16), "Model 03")
	action := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, ActionSelectModel{}, action)
	selected := action.(ActionSelectModel)
	require.Equal(t, config.SelectedModelTypeSmall, selected.ModelType)
	require.Equal(t, "id03", selected.Model.Model)

	o.Update(tea.KeyPressMsg{Code: 'z', Text: "z"})
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	drawModelPicker(o, 72, 16)
	require.Nil(t, o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}))
}
