package recording

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func rootWith(
	t *testing.T,
	text string,
) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	require.NoError(t, root.WriteFile("printed", []byte(text), 0o600))
	return root
}

func TestFiles_MissingIsNoFailure(
	t *testing.T,
) {
	refused := errors.New("refused")
	root := rootWith(t, "text")

	size, err := sizeOf(root, "missing")

	require.NoError(t, err)
	assert.Zero(t, size)
	require.NoError(t, removeIfPresent(root, "missing"))
	require.NoError(t, ignoreMissing(ErrNoFile))
	assert.ErrorIs(t, noFile(fs.ErrNotExist), ErrNoFile)
	assert.ErrorIs(t, noFile(refused), refused)
	assert.ErrorIs(t, ignoreMissing(refused), refused)
}

func TestCopyEnd_KeepsTheEndOnly(
	t *testing.T,
) {
	root := rootWith(t, "0123456789")

	require.NoError(t, copyEnd(root, "printed", "copy", 10, 4))

	kept, err := root.ReadFile("copy")
	require.NoError(t, err)
	assert.Equal(t, "6789", string(kept))
	require.ErrorIs(t, copyEnd(root, "missing", "copy", 10, 4), fs.ErrNotExist)
	assert.Error(t, copyEnd(root, "printed", ".", 10, 4))
}

func TestEmpty_LeavesAnEmptyFile(
	t *testing.T,
) {
	root := rootWith(t, "text")

	require.NoError(t, empty(root, "printed"))

	size, err := sizeOf(root, "printed")
	require.NoError(t, err)
	assert.Zero(t, size)
	assert.ErrorIs(t, empty(root, "missing"), fs.ErrNotExist)
}
