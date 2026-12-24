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

func TestAppendTo_AddsOnlyThePartThatIsAsked(
	t *testing.T,
) {
	root := rootWith(t, "0123456789")

	end, err := appendTo(root, "copy", "printed", 2, 3)
	require.NoError(t, err)
	assert.Equal(t, int64(5), end)
	end, err = appendTo(root, "copy", "printed", end, 100)
	require.NoError(t, err)
	assert.Equal(t, int64(10), end)

	kept, err := root.ReadFile("copy")
	require.NoError(t, err)
	assert.Equal(t, "23456789", string(kept))
}

func TestAppendTo_CannotBeOpened_AddsNothing(
	t *testing.T,
) {
	root := rootWith(t, "0123456789")

	end, err := appendTo(root, "copy", "missing", 2, 3)
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.Equal(t, int64(2), end)
	end, err = appendTo(root, ".", "printed", 2, 3)
	require.Error(t, err)
	assert.Equal(t, int64(2), end)
}

func TestCreate_IsEmptyAfterwards(
	t *testing.T,
) {
	root := rootWith(t, "text")

	require.NoError(t, create(root, "printed"))

	size, err := sizeOf(root, "printed")
	require.NoError(t, err)
	assert.Zero(t, size)
	assert.ErrorContains(t, create(root, "."), "recording: create")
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
