package stringext

import (
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/require"
)

func TestNormalizeSpaceWhitespaceOnly(t *testing.T) {
	t.Parallel()
	require.Empty(t, NormalizeSpace("\t\r\n \u00a0\u2003\n"))
}

func TestNormalizeSpaceUnicodeOuterPadding(t *testing.T) {
	t.Parallel()
	require.Equal(t, "左\u00a0右", NormalizeSpace("\u3000左\u00a0右\u2002"))
}

func TestNormalizeSpaceRetainsParagraphBreaks(t *testing.T) {
	t.Parallel()
	require.Equal(t, "intro\n\n\noutro", NormalizeSpace("\nintro\r\n\r\n\noutro\r\n"))
}

func TestNormalizeSpacePreservesInternalIndentation(t *testing.T) {
	t.Parallel()
	require.Equal(t, "if ok {\n        call()\n}", NormalizeSpace("if ok {\n\t\tcall()\n}"))
}

func TestNormalizeSpaceDoesNotTrimEveryLine(t *testing.T) {
	t.Parallel()
	require.Equal(t, "one  \n  two", NormalizeSpace("  one  \r\n  two  "))
}

func TestNormalizeSpaceTabsAreFixedWidth(t *testing.T) {
	t.Parallel()
	require.Equal(t, "x    y\nlong    z", NormalizeSpace("x\ty\nlong\tz"))
}

func TestNormalizeSpaceKeepsStandaloneCarriageReturn(t *testing.T) {
	t.Parallel()
	require.Equal(t, "10%\r20%\ndone", NormalizeSpace("10%\r20%\r\ndone"))
}

func TestNormalizeSpacePreservesZeroWidthText(t *testing.T) {
	t.Parallel()
	require.Equal(t, "\u200b a \u200b", NormalizeSpace(" \u200b a \u200b "))
}

func TestNormalizeSpaceDoesNotNormalizeUnicodeComposition(t *testing.T) {
	t.Parallel()
	require.Equal(t, "e\u0301\né", NormalizeSpace("\te\u0301\r\né "))
}

func TestNormalizeSpaceRetainsUndecodableBytes(t *testing.T) {
	t.Parallel()
	require.Equal(t, "\xff    \xfe", NormalizeSpace(" \xff\t\xfe\n"))
}

func TestCapitalizeMixedCaseWords(t *testing.T) {
	t.Parallel()
	require.Equal(t, "Hello World", Capitalize("hELLo WORLD"))
}

func TestCapitalizeKeepsLayout(t *testing.T) {
	t.Parallel()
	require.Equal(t, "  One\tTwo\nThree  ", Capitalize("  one\ttwo\nthree  "))
}

func TestCapitalizeHyphenatedHeading(t *testing.T) {
	t.Parallel()
	require.Equal(t, "Read-Only Mode", Capitalize("read-only mode"))
}

func TestCapitalizeInternalApostrophe(t *testing.T) {
	t.Parallel()
	require.Equal(t, "Don't Stop", Capitalize("don't stop"))
}

func TestCapitalizeAccentedLettersAndUncasedScripts(t *testing.T) {
	t.Parallel()
	require.Equal(t, "Été 東京 Über", Capitalize("été 東京 über"))
}

func FuzzNormalizeSpaceReference(f *testing.F) {
	f.Add("\t\r\n  hello\n\tworld\u00a0")
	f.Add("a\r\r\nb\n")
	f.Add("\xff\t\xfe")
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 16<<10 {
			t.Skip()
		}
		var out strings.Builder
		for i := 0; i < len(s); i++ {
			switch {
			case s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n':
				continue
			case s[i] == '\t':
				out.WriteString("    ")
			default:
				out.WriteByte(s[i])
			}
		}
		require.Equal(t, strings.TrimFunc(out.String(), unicode.IsSpace), NormalizeSpace(s))
	})
}

func FuzzCapitalizeASCIIWords(f *testing.F) {
	f.Add("zONE TWO", "third")
	f.Add("miXeD", "case")
	f.Fuzz(func(t *testing.T, a, b string) {
		if len(a)+len(b) > 4096 {
			t.Skip()
		}
		word := func(s string) string {
			return strings.Map(func(r rune) rune {
				if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
					return r
				}
				return -1
			}, s)
		}
		title := func(s string) string {
			if s == "" {
				return ""
			}
			return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
		}
		x, y := word(a), word(b)
		require.Equal(t, title(x)+"\n"+title(y), Capitalize(x+"\n"+y))
	})
}

func BenchmarkNormalizeSpaceEditorText(b *testing.B) {
	input := strings.Repeat("  func 表示() {\r\n\t\tprint(\"ok\")\r\n}\r\n", 200)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	for b.Loop() {
		NormalizeSpace(input)
	}
}

func BenchmarkCapitalizeMixedHeadings(b *testing.B) {
	input := strings.Repeat("résumé for 東京 — read-only status\n", 40)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	for b.Loop() {
		Capitalize(input)
	}
}
