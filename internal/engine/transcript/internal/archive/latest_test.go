package archive

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

const latestHalf = 10

func TestLatest_NamedAndUnnamed(
	t *testing.T,
) {
	folder := t.TempDir()
	_, file, err := recording.Create(folder, "run-1", latestHalf)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.NoError(t, nameLatest(folder, "run-1"))

	got, err := loadLatest(folder, latestHalf)

	require.NoError(t, err)
	assert.Equal(t, "run-1", got.ID)
	require.NoError(t, unnameLatest(folder))
	require.NoError(t, unnameLatest(folder))
	_, err = loadLatest(folder, latestHalf)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestLatest_FolderIsGone_IsSaid(
	t *testing.T,
) {
	gone := filepath.Join(t.TempDir(), "gone")

	assert.ErrorIs(t, nameLatest(gone, "run-1"), fs.ErrNotExist)
	_, err := loadLatest(gone, latestHalf)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestLatest_NamesARunThatIsGone_IsSaid(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, nameLatest(folder, "run-1"))

	_, err := loadLatest(folder, latestHalf)

	assert.Error(t, err)
}

func TestUnnameLatest_CantBeRemoved_IsSaid(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(folder, latestFile, "full"), 0o700))

	assert.Error(t, unnameLatest(folder))
}
