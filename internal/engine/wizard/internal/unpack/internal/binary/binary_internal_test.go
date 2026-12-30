package binary

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/unpack/internal/models"
)

var errReadFailed = errors.New("read failed")

type failingReaderAt struct{}

func (failingReaderAt) ReadAt(
	_ []byte,
	_ int64,
) (int, error) {
	return 0, errReadFailed
}

func TestCopyExecutable_ReadFailureRemovesOutput(t *testing.T) {
	out := filepath.Join(t.TempDir(), "tool")

	err := copyExecutable(failingReaderAt{}, 8, out)

	require.Error(t, err)
	assert.ErrorIs(t, err, errReadFailed)
	assert.NoFileExists(t, out)
}

func TestChmodExecutable_MissingFile(t *testing.T) {
	err := chmodExecutable(filepath.Join(t.TempDir(), "missing"))

	require.Error(t, err)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestUnpack_OverAnExecutableInUse_PutsItAsideUntilTheNextTime(
	t *testing.T,
) {
	dir := t.TempDir()
	from := filepath.Join(t.TempDir(), "download")
	refuse := func(string) error { return errors.New("in use") }
	unpack := func(content string, remove func(string) error) {
		require.NoError(t, os.WriteFile(from, []byte(content), 0o600))
		src, err := os.Open(from)
		require.NoError(t, err)
		defer func() { _ = src.Close() }()
		_, err = (&binary{src: src, maxBytes: 1 << 10, remove: remove}).Unpack(context.Background(), models.Target{Dir: dir, Name: "tool"})
		require.NoError(t, err)
		got, err := os.ReadFile(filepath.Join(dir, "tool"))
		require.NoError(t, err)
		assert.Equal(t, content, string(got))
	}
	asides := func() []string {
		found, err := filepath.Glob(filepath.Join(dir, ".tool.quiver-old-*"))
		require.NoError(t, err)
		return found
	}

	unpack("MZ v1", os.Remove)
	unpack("MZ v2", refuse)
	assert.Len(t, asides(), 1)

	unpack("MZ v3", os.Remove)
	assert.Empty(t, asides())
}

func TestUnpack_OverAFolderWithFilesInIt_Fails(
	t *testing.T,
) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "tool", "own"), 0o750))
	from := filepath.Join(t.TempDir(), "download")
	require.NoError(t, os.WriteFile(from, []byte("MZ"), 0o600))
	src, err := os.Open(from)
	require.NoError(t, err)
	t.Cleanup(func() { _ = src.Close() })

	_, err = (&binary{src: src, maxBytes: 1 << 10, remove: os.Remove}).Unpack(context.Background(), models.Target{Dir: dir, Name: "tool"})

	require.ErrorIs(t, err, fs.ErrExist)
	assert.DirExists(t, filepath.Join(dir, "tool", "own"))
}
