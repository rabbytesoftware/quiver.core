package archive

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func filled(
	t *testing.T,
	names ...string,
) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "arrow", "_execute")
	require.NoError(t, os.MkdirAll(folder, 0o700))
	for _, name := range names {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), nil, 0o600))
	}
	return folder
}

func TestKeepOnly_KeepsTheFilesOfTheRunAndItsName(
	t *testing.T,
) {
	folder := filled(t, "one.log", "one.old", "two.log", latestFile)

	require.NoError(t, keepOnly(folder, []*held{{Run: Run{ID: "one"}}}))

	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Len(t, entries, 3)
	assert.NoFileExists(t, filepath.Join(folder, "two.log"))
	assert.Error(t, keepOnly(filepath.Join(folder, "gone"), []*held{{Run: Run{ID: "one"}}}))
}

func TestKeepOnly_NothingIsKept_TheFolderGoes(
	t *testing.T,
) {
	folder := filled(t, "one.log", latestFile)

	require.NoError(t, keepOnly(folder, nil))

	assert.NoDirExists(t, filepath.Dir(folder))
}

func TestFoldersIn_AreNotItsFiles(
	t *testing.T,
) {
	folder := filled(t, "one.log")

	assert.Equal(t, []string{"_execute"}, foldersIn(filepath.Dir(folder)))
	assert.Empty(t, foldersIn(folder))
	assert.Empty(t, foldersIn(filepath.Join(folder, "gone")))
}

func TestTidy_RemovesOnlyWhatIsEmpty(
	t *testing.T,
) {
	full, empty := filled(t, "one.log"), filled(t)

	tidy(full)
	tidy(empty)

	assert.DirExists(t, full)
	assert.NoDirExists(t, filepath.Dir(empty))
}
