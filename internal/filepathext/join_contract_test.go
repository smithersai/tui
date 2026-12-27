package filepathext

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSmartJoinBothEmpty(t *testing.T) {
	t.Parallel()
	require.Empty(t, SmartJoin("", ""))
	require.False(t, SmartIsAbs(""))
}

func TestSmartJoinEmptyBaseCleansRelativeInput(t *testing.T) {
	t.Parallel()
	require.Equal(t, filepath.FromSlash("src/main.go"), SmartJoin("", "./src//main.go"))
}

func TestSmartJoinEmptyChildCleansBase(t *testing.T) {
	t.Parallel()
	require.Equal(t, filepath.FromSlash("app/src"), SmartJoin("app/tmp/../src/", ""))
}

func TestSmartJoinParentSelectsSibling(t *testing.T) {
	t.Parallel()
	require.Equal(t, filepath.FromSlash("work/docs/guide.md"), SmartJoin("work/app", "../docs/guide.md"))
}

func TestSmartJoinUnresolvedRelativeParents(t *testing.T) {
	t.Parallel()
	require.Equal(t, filepath.FromSlash("../shared"), SmartJoin("app", "../../shared"))
}

func TestSmartJoinAbsoluteSpellingIsPreserved(t *testing.T) {
	t.Parallel()
	const target = "/docs//draft/../guide/"
	require.Equal(t, target, SmartJoin("app", target))
}

func TestSmartJoinRootOverridesBase(t *testing.T) {
	t.Parallel()
	require.Equal(t, "/", SmartJoin("work/project", "/"))
}

func TestSmartJoinDoesNotExpandHomeNotation(t *testing.T) {
	t.Parallel()
	require.Equal(t, filepath.FromSlash("app/~/notes"), SmartJoin("app", "~/notes"))
}

func TestSmartJoinKeepsLiteralSpacesAndUnicode(t *testing.T) {
	t.Parallel()
	require.Equal(t, filepath.FromSlash("工作/ file name "), SmartJoin("工作", " file name "))
}

func TestSmartIsAbsNativeDriveSyntax(t *testing.T) {
	t.Parallel()
	require.Equal(t, runtime.GOOS == "windows", SmartIsAbs("C:\\work\\main.go"))
	require.False(t, SmartIsAbs("C:main.go"))
}

func TestSmartIsAbsSingleBackslashRoot(t *testing.T) {
	t.Parallel()
	const name = "\\project\\file"
	if runtime.GOOS == "windows" {
		require.True(t, SmartIsAbs(name))
		require.Equal(t, name, SmartJoin("C:\\base", name))
		return
	}
	require.False(t, SmartIsAbs(name))
	require.Equal(t, "base/"+name, SmartJoin("base", name))
}

func TestSmartJoinDoubleSlashShare(t *testing.T) {
	t.Parallel()
	const share = "//files/team/project"
	require.True(t, SmartIsAbs(share))
	require.Equal(t, share, SmartJoin("base", share))
}

func FuzzSmartJoinAbsoluteOverride(f *testing.F) {
	f.Add("work", "nested/./file")
	f.Add("", "/share/folder")
	f.Fuzz(func(t *testing.T, base, suffix string) {
		if len(base)+len(suffix) > 8192 {
			t.Skip()
		}
		target := "/" + suffix
		require.True(t, SmartIsAbs(target))
		require.Equal(t, target, SmartJoin(base, target))
	})
}

func FuzzSmartJoinRelativeCleaning(f *testing.F) {
	f.Add("src", "./nested/../test.go")
	f.Add("", "docs/guide.txt")
	f.Fuzz(func(t *testing.T, parent, child string) {
		if len(parent)+len(child) > 8192 {
			t.Skip()
		}
		relative := "src/" + child
		require.False(t, SmartIsAbs(relative))
		require.Equal(t, filepath.Join(parent, relative), SmartJoin(parent, relative))
	})
}

func BenchmarkSmartJoinNestedRelative(b *testing.B) {
	parent := strings.Repeat("workspace/module/", 24)
	child := strings.Repeat("../", 12) + "doc/index.md"
	b.ReportAllocs()
	for b.Loop() {
		SmartJoin(parent, child)
	}
}

func BenchmarkSmartJoinAbsoluteOverride(b *testing.B) {
	child := "/" + strings.Repeat("module/", 32) + "index.go"
	b.ReportAllocs()
	for b.Loop() {
		SmartJoin("workspace", child)
	}
}
