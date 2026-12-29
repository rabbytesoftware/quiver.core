package resolvers

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloneFile_Write_AllFilesShareTheLimit(
	t *testing.T,
) {
	folder := madeFolder(t, t.TempDir(), 6, context.Background().Err)
	first, err := folder.TempFile("", "first")
	require.NoError(t, err)
	second, err := folder.TempFile("", "second")
	require.NoError(t, err)

	_, upToIt := first.Write([]byte("four"))
	_, overIt := second.Write([]byte("four"))

	require.NoError(t, upToIt)
	require.ErrorIs(t, overIt, ErrRepositoryTooLarge)
	assert.NoError(t, folder.remove())
}

func TestCloneFile_Read_EndsWithTheContext(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(context.Background())
	folder := madeFolder(t, t.TempDir(), 1, ctx.Err)
	file, err := folder.TempFile("", "file")
	require.NoError(t, err)

	_, whileWanted := file.Read(make([]byte, 1))
	cancel()
	_, afterwards := file.Read(make([]byte, 1))

	require.ErrorIs(t, whileWanted, io.EOF)
	require.ErrorIs(t, afterwards, context.Canceled)
	assert.NoError(t, folder.remove())
}
