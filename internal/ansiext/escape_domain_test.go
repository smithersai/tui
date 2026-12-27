package ansiext

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

// Check the complete scalar domain against a literal control-picture table.
// Compare small blocks so a failure identifies a narrow range of code points.
func TestEscapeScalarDomain(t *testing.T) {
	t.Parallel()
	pictures := []rune("␀␁␂␃␄␅␆␇␈␉␊␋␌␍␎␏␐␑␒␓␔␕␖␗␘␙␚␛␜␝␞␟")
	checked := 0
	for start := rune(0); start <= utf8.MaxRune; start += 256 {
		var input, want strings.Builder
		for r := start; r < start+256; r++ {
			if !utf8.ValidRune(r) {
				continue
			}
			checked++
			input.WriteRune(r)
			switch {
			case r < rune(len(pictures)):
				want.WriteRune(pictures[r])
			case r == 127:
				want.WriteRune('␡')
			default:
				want.WriteRune(r)
			}
		}
		got := Escape(input.String())
		if got != want.String() {
			t.Fatalf("Unexpected replacement in block starting at %U", start)
		}
	}
	require.Equal(t, 0x110000-0x800, checked)
}
