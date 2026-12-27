package ansiext

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestEscapeAllC0PicturesInOrder(t *testing.T) {
	t.Parallel()
	var input strings.Builder
	for i := range 32 {
		input.WriteRune(rune(i))
	}
	require.Equal(t, "␀␁␂␃␄␅␆␇␈␉␊␋␌␍␎␏␐␑␒␓␔␕␖␗␘␙␚␛␜␝␞␟", Escape(input.String()))
}

func TestEscapeShowsLineEndingsInOneRow(t *testing.T) {
	t.Parallel()
	got := Escape("a\r\nb\nc\rd")
	require.Equal(t, "a␍␊b␊c␍d", got)
	require.Equal(t, 8, ansi.StringWidth(got))
}

func TestEscapeTabAndBackspaceAreVisibleCells(t *testing.T) {
	t.Parallel()
	got := Escape("A\t界\bB")
	require.Equal(t, "A␉界␈B", got)
	require.Equal(t, 6, ansi.StringWidth(got))
}

func TestEscapeMakesStyleDelimitersReadable(t *testing.T) {
	t.Parallel()
	got := Escape("\x1b[31mred\x1b[0m")
	require.Equal(t, "␛[31mred␛[0m", got)
	require.Equal(t, got, ansi.Strip(got))
}

func TestEscapePreservesExistingControlPictures(t *testing.T) {
	t.Parallel()
	require.Equal(t, "␛␛␡␡", Escape("␛\x1b␡\x7f"))
}

func TestEscapeDoesNotSplitGraphemes(t *testing.T) {
	t.Parallel()
	require.Equal(t, "👩‍💻␀e\u0301", Escape("👩‍💻\x00e\u0301"))
}

func TestEscapePreservesPrintableRangeBoundaries(t *testing.T) {
	t.Parallel()
	require.Equal(t, "␟ !~␡\u00a0", Escape("\x1f !~\x7f\u00a0"))
}

func TestEscapeRepairsMalformedTextAroundControls(t *testing.T) {
	t.Parallel()
	got := Escape("\xff\xfe\n\x80")
	require.True(t, utf8.ValidString(got))
	require.Equal(t, "��␊�", got)
}

func TestEscapeVerticalSpacingKeepsIndependentPictures(t *testing.T) {
	t.Parallel()
	require.Equal(t, "row␋next␌page", Escape("row\vnext\fpage"))
}

func FuzzEscapeStableDisplay(f *testing.F) {
	f.Add("status\t✔\n")
	f.Add("\x00\x7f\x1b[0m")
	f.Add("\xff\xfe")
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 16<<10 {
			t.Skip()
		}
		got := Escape(input)
		require.True(t, utf8.ValidString(got))
		require.Equal(t, utf8.RuneCountInString(input), utf8.RuneCountInString(got))
		require.Equal(t, got, Escape(got))
		for _, r := range got {
			if r < ' ' || r == ansi.DEL {
				t.Fatalf("Unescaped control %U", r)
			}
		}
	})
}

func FuzzEscapePreservesOtherRunes(f *testing.F) {
	f.Add("あ␛é", "\t")
	f.Add("a\nb", "Z")
	f.Fuzz(func(t *testing.T, text, separator string) {
		if len(text)+len(separator) > 8192 {
			t.Skip()
		}
		plain := strings.Map(func(r rune) rune {
			if r < ' ' || r == ansi.DEL {
				return -1
			}
			return r
		}, text)
		require.Equal(t, plain+Escape(separator)+plain, Escape(plain+separator+plain))
	})
}

func BenchmarkEscapePlainUnicode(b *testing.B) {
	text := strings.Repeat("✔ résumé 表示 👩‍💻 ", 250)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		Escape(text)
	}
}

func BenchmarkEscapeControlHeavyRows(b *testing.B) {
	text := strings.Repeat("key\tvalue\r\n", 512)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		Escape(text)
	}
}
