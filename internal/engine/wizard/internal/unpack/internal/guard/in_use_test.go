package guard_test

import (
	"archive/tar"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/unpack/internal/guard"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/unpack/mocks"
)

func release(
	version string,
) []mocks.TarEntry {
	return []mocks.TarEntry{
		{Name: "a", Body: version, Mode: 0o644, Flag: tar.TypeReg},
		{Name: "bin/tool", Body: version, Mode: 0o755, Flag: tar.TypeReg},
		{Name: "z", Body: version, Mode: 0o644, Flag: tar.TypeReg},
	}
}

func assertRelease(
	t *testing.T,
	dir string,
	version string,
) {
	t.Helper()
	for _, name := range []string{"a", filepath.Join("bin", "tool"), "z"} {
		assert.Equal(t, version, mocks.ReadString(t, filepath.Join(dir, name)))
	}
}

func asideCount(
	t *testing.T,
	dir string,
) int {
	t.Helper()
	top, err := filepath.Glob(filepath.Join(dir, ".*.quiver-old-*"))
	require.NoError(t, err)
	nested, err := filepath.Glob(filepath.Join(dir, "bin", ".*.quiver-old-*"))
	require.NoError(t, err)
	return len(top) + len(nested)
}

func TestFile_OverFilesInUse_PutsThemAsideUntilTheNextTime(
	t *testing.T,
) {
	dir := t.TempDir()
	_, err := applyEntries(t, dir, release("v1"))
	require.NoError(t, err)

	g, err := applyEntries(t, dir, release("v2"), guard.RefuseRemoval(errors.New("in use")))

	require.NoError(t, err)
	assertRelease(t, dir, "v2")
	assert.Equal(t, 3, asideCount(t, dir))
	assert.Equal(t, []string{"a", "bin", "z"}, g.TopLevel())

	_, err = applyEntries(t, dir, release("v3"))
	require.NoError(t, err)
	assertRelease(t, dir, "v3")
	assert.Zero(t, asideCount(t, dir))
}

func TestFile_OverAFolderWithFilesInIt_FailsAndKeepsIt(
	t *testing.T,
) {
	dir := t.TempDir()
	own := mocks.WriteFile(t, filepath.Join(dir, "a", "own"), []byte("own"))

	_, err := applyEntries(t, dir, release("v1"))

	require.ErrorIs(t, err, os.ErrExist)
	assert.Equal(t, "own", mocks.ReadString(t, own))
}
