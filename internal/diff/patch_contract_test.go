package diff

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPatchNewBlankLine(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("first\nlast\n", "first\n\nlast\n", "file")
	require.Contains(t, patch, "\n+\n")
	require.Equal(t, 1, added)
	require.Zero(t, removed)
}

func TestPatchDeleteWhitespaceOnlyLine(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("a\n \t \nb\n", "a\nb\n", "file")
	require.Contains(t, patch, "\n- \t \n")
	require.Zero(t, added)
	require.Equal(t, 1, removed)
}

func TestPatchUnterminatedReplacement(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("old", "new", "file")
	require.Contains(t, patch, "-old")
	require.Contains(t, patch, "+new")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
}

func TestPatchFinalNewlineIsAnEdit(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("last", "last\n", "file")
	require.Contains(t, patch, "No newline at end of file")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
}

func TestPatchLeadingChangeRetainsContext(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("tail\n", "head\ntail\n", "file")
	require.Contains(t, patch, "\n+head\n tail\n")
	require.Equal(t, 1, added)
	require.Zero(t, removed)
}

func TestPatchTrailingRemovalRetainsContext(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("head\ntail\n", "head\n", "file")
	require.Contains(t, patch, "\n head\n-tail\n")
	require.Zero(t, added)
	require.Equal(t, 1, removed)
}

func TestPatchChangesSeparatedByUnchangedBlock(t *testing.T) {
	t.Parallel()
	middle := strings.Repeat("unchanged\n", 20)
	patch, added, removed := GenerateDiff("before\n"+middle+"last\n", "after\n"+middle+"end\n", "file")
	require.Equal(t, 2, strings.Count(patch, "\n@@ "))
	require.Equal(t, 2, added)
	require.Equal(t, 2, removed)
	require.NotContains(t, patch, middle)
}

func TestPatchContextLookingLikeEdits(t *testing.T) {
	t.Parallel()
	context := "+context\n-context\n"
	patch, added, removed := GenerateDiff(context+"old\n", context+"new\n", "file")
	require.Contains(t, patch, " +context\n -context\n")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
}

func TestPatchSignedNumericLines(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("-10\n", "+12\n", "amounts")
	require.Contains(t, patch, "\n--10\n")
	require.Contains(t, patch, "\n++12\n")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
}

func TestPatchDuplicatesCountOccurrences(t *testing.T) {
	t.Parallel()
	_, added, removed := GenerateDiff("same\nsame\nsame\n", "same\n", "repeated")
	require.Zero(t, added)
	require.Equal(t, 2, removed)
}

func TestPatchPreservesUnicodeFileNameAndText(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("café\n", "茶 🍵\n", "文書/my notes.txt")
	require.Contains(t, patch, "a/文書/my notes.txt")
	require.Contains(t, patch, "b/文書/my notes.txt")
	require.Contains(t, patch, "-café\n")
	require.Contains(t, patch, "+茶 🍵\n")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
}

func TestPatchIndentationChangesAreNotCollapsed(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("\tx\n", "    x\n", "Makefile")
	require.Contains(t, patch, "\n-\tx\n")
	require.Contains(t, patch, "\n+    x\n")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
}

func TestPatchAdjacentEditsShareAHunk(t *testing.T) {
	t.Parallel()
	patch, added, removed := GenerateDiff("old\nkeep\nother\n", "new\nkeep\nchanged\n", "file")
	require.Equal(t, 1, strings.Count(patch, "\n@@ "))
	require.Contains(t, patch, "\n keep\n")
	require.Equal(t, 2, added)
	require.Equal(t, 2, removed)
}

func TestPatchLineMoveHasBalancedCounts(t *testing.T) {
	t.Parallel()
	_, added, removed := GenerateDiff("a\nb\nc\nd\n", "b\nc\nd\na\n", "file")
	require.Equal(t, 1, added)
	require.Equal(t, 1, removed)
}

// Encode arbitrary bytes as complete text lines with stable, unambiguous
// prefixes so the line balance is independent of hunk layout.
func patchLines(data []byte) string {
	var result strings.Builder
	for _, value := range data {
		result.WriteString("value ")
		result.WriteRune('Ā' + rune(value))
		result.WriteByte('\n')
	}
	return result.String()
}

func FuzzPatchLineBalance(f *testing.F) {
	f.Add([]byte("abc"), []byte("bcda"))
	f.Add([]byte("aaaa"), []byte("a"))
	f.Add([]byte{}, []byte("new"))
	f.Fuzz(func(t *testing.T, a, b []byte) {
		if len(a)+len(b) > 256 {
			t.Skip()
		}
		before, after := patchLines(a), patchLines(b)
		patch, added, removed := GenerateDiff(before, after, "file")
		require.Equal(t, len(b)-len(a), added-removed)
		require.LessOrEqual(t, added, len(b))
		require.LessOrEqual(t, removed, len(a))
		require.Equal(t, before == after, patch == "")
	})
}

func FuzzPatchAppendOnly(f *testing.F) {
	f.Add([]byte("base"), []byte("extra"))
	f.Add([]byte("line"), []byte{})
	f.Fuzz(func(t *testing.T, a, b []byte) {
		if len(a)+len(b) > 512 {
			t.Skip()
		}
		base := patchLines(a)
		_, added, removed := GenerateDiff(base, base+patchLines(b), "append")
		require.Equal(t, len(b), added)
		require.Zero(t, removed)
	})
}

func BenchmarkPatchSparseChanges(b *testing.B) {
	middle := strings.Repeat("common line\n", 1000)
	before := "before\n" + middle + "end\n"
	after := "after\n" + middle + "changed\n"
	b.ReportAllocs()
	for b.Loop() {
		GenerateDiff(before, after, "large.txt")
	}
}

func BenchmarkPatchReplaceBlock(b *testing.B) {
	before := strings.Repeat("original\n", 128)
	after := strings.Repeat("replacement\n", 128)
	b.ReportAllocs()
	for b.Loop() {
		GenerateDiff(before, after, "block.txt")
	}
}

func BenchmarkPatchUnchanged(b *testing.B) {
	input := strings.Repeat("no changes here\n", 500)
	b.ReportAllocs()
	for b.Loop() {
		GenerateDiff(input, input, "unchanged.txt")
	}
}
