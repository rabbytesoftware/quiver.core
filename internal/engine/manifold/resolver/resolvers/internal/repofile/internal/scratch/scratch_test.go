package scratch

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScratch_Remove_ClosesAndRemovesWhatIsLeft(
	t *testing.T,
) {
	parent := t.TempDir()
	s, err := New(parent, 1<<20, noEnd)
	require.NoError(t, err)
	left, err := diskOf(s).Create("left")
	require.NoError(t, err)
	closed, err := diskOf(s).Create("closed")
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	require.NoError(t, s.Remove())

	entries, err := os.ReadDir(parent)
	require.NoError(t, err)
	assert.Empty(t, entries)
	_, err = left.Read(make([]byte, 1))
	assert.ErrorIs(t, err, os.ErrClosed)
}

func TestScratch_New_WithoutAFolder(
	t *testing.T,
) {
	_, err := New(filepath.Join(t.TempDir(), "gone"), 1, noEnd)

	assert.ErrorIs(t, err, os.ErrNotExist)
}

func noEnd() error {
	return nil
}

func TestScratch_NothingGoesOnOnceNobodyWaits(
	t *testing.T,
) {
	ctx, leave := context.WithCancel(context.Background())
	s, err := New(t.TempDir(), 1<<20, ctx.Err)
	require.NoError(t, err)
	held, err := diskOf(s).Create("held")
	require.NoError(t, err)
	_, err = held.Write([]byte("before"))
	require.NoError(t, err)

	leave()

	_, writing := held.Write([]byte("after"))
	_, reading := held.Read(make([]byte, 1))
	_, readingAt := held.ReadAt(make([]byte, 1), 0)
	assert.Equal(t, []error{context.Canceled, context.Canceled, context.Canceled}, []error{writing, reading, readingAt})
	assert.NoError(t, s.Remove())
}

func diskOf(
	s Scratch,
) *disk {
	return s.(*scratch).disk
}
