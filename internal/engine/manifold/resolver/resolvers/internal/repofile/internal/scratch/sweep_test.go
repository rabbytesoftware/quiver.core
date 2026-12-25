package scratch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSweep_RemovesOnlyWhatNobodyUses(
	t *testing.T,
) {
	parent := t.TempDir()
	used, err := New(parent, 1, noEnd)
	require.NoError(t, err)
	left := filepath.Join(parent, prefix+"left")
	require.NoError(t, os.MkdirAll(filepath.Join(left, "objects"), folderMode))
	require.NoError(t, os.WriteFile(left+claimSuffix, nil, 0o600))
	other := filepath.Join(parent, "something else")
	require.NoError(t, os.Mkdir(other, folderMode))

	require.NoError(t, Sweep(parent))

	assert.NoDirExists(t, left)
	assert.NoFileExists(t, left+claimSuffix)
	assert.DirExists(t, used.(*scratch).folder)
	assert.DirExists(t, other)
	require.NoError(t, used.Remove())
	entries, err := os.ReadDir(parent)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestSweep_WithoutAFolder(
	t *testing.T,
) {
	assert.ErrorIs(t, Sweep(filepath.Join(t.TempDir(), "gone")), os.ErrNotExist)
}
