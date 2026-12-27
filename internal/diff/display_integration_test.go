package diff_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/ansiext"
	"github.com/charmbracelet/crush/internal/diff"
	"github.com/charmbracelet/crush/internal/filepathext"
	"github.com/charmbracelet/crush/internal/stringext"
)

func TestDisplayPatchUsesResolvedWorkspaceLabel(t *testing.T) {
	t.Parallel()
	name := filepath.ToSlash(filepathext.SmartJoin("app/src", "../docs/guide.md"))
	patch, added, removed := diff.GenerateDiff("old\n", "new\n", name)
	require.Contains(t, patch, "--- a/app/docs/guide.md\n+++ b/app/docs/guide.md\n")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
}

func TestDisplayPatchEscapesControlsAfterAccounting(t *testing.T) {
	t.Parallel()
	patch, added, removed := diff.GenerateDiff("a\n", "a\n\t界\b\n", "preview.txt")
	require.Equal(t, 1, added)
	require.Zero(t, removed)
	widths := make(map[string]int)
	for line := range strings.SplitSeq(patch, "\n") {
		row := ansiext.Escape(line)
		widths[row] = ansi.StringWidth(row)
	}
	require.Equal(t, 5, widths["+␉界␈"])
}

func TestDisplayNormalizedPreviewDoesNotChangeRawDiff(t *testing.T) {
	t.Parallel()
	before := "title\n\tbody\n"
	after := "title\n    body\n"
	require.Equal(t, stringext.NormalizeSpace(before), stringext.NormalizeSpace(after))
	patch, added, removed := diff.GenerateDiff(before, after, "example.txt")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
	require.Contains(t, ansiext.Escape(patch), "-␉body␊+    body")
}
