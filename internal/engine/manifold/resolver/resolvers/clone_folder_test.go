package resolvers

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func madeFolder(
	t *testing.T,
	parent string,
	limit int64,
	ended func() error,
) *cloneFolder {
	t.Helper()
	folder, err := newCloneFolder(parent, limit, ended)
	require.NoError(t, err)
	return folder
}

func TestCloneFolder_Remove_ClosesWhatWasLeftOpen(
	t *testing.T,
) {
	parent := t.TempDir()
	folder := madeFolder(t, parent, 1, context.Background().Err)
	written, err := folder.TempFile("objects", "pack")
	require.NoError(t, err)
	read, err := folder.Open(written.Name())
	require.NoError(t, err)
	require.NoError(t, read.Close())

	require.NoError(t, folder.remove())

	require.ErrorIs(t, written.Close(), os.ErrClosed)
	assertEmpty(t, parent)
}

func TestCloneFolder_Open_NoSuchFile(
	t *testing.T,
) {
	folder := madeFolder(t, t.TempDir(), 1, context.Background().Err)

	_, err := folder.Open("gone")

	require.ErrorIs(t, err, os.ErrNotExist)
	assert.NoError(t, folder.remove())
}
