package list

import (
	"testing"

	"github.com/stretchr/testify/require"
)

type wrappingItem string

func (s wrappingItem) Render(width int) string {
	if width == 1 && len(s) > 1 {
		return string(s[:1]) + "\n" + string(s[1:])
	}
	return string(s)
}

func TestResizeAfterKeyboardSelection(t *testing.T) {
	t.Parallel()
	l := NewList(wrappingItem("a"), wrappingItem("bc"))
	l.SetSize(1, 1)
	require.True(t, l.SelectFirst())
	require.True(t, l.SelectNext())
	l.ScrollToSelected()
	require.Equal(t, "c", l.Render())
	l.SetSize(2, 1)
	require.Equal(t, "bc", l.Render())
	require.True(t, l.SelectPrev())
	l.ScrollToSelected()
	require.Equal(t, "a", l.Render())
}

func TestClearAndAppend(t *testing.T) {
	t.Parallel()
	l := NewList(wrappingItem("a"))
	l.SetSize(1, 1)
	l.SetItems()
	l.AppendItems(wrappingItem("b"))
	require.Equal(t, "b", l.Render())
	l.SetItems()
	l.ScrollToIndex(0)
	l.AppendItems(wrappingItem("c"))
	require.Equal(t, "c", l.Render())
}
