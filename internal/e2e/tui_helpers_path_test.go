package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHideHostTool(t *testing.T) {
	t.Parallel()

	withTool, without := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(withTool, "jjhub"), nil, 0o755))
	path := strings.Join([]string{withTool, without}, string(os.PathListSeparator))

	env := hideHostTool([]string{"HOME=/h", "PATH=" + path, "MANPATH=" + path}, "jjhub")
	require.Equal(t, []string{"HOME=/h", "PATH=" + without, "MANPATH=" + path}, env)

	// A fake supplied by a test stays visible because prefixes are added afterwards.
	require.Contains(t, prependEnvPath(env, withTool), "PATH="+path)
}
