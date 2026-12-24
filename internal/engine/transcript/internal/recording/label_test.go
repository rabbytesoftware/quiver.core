package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestCreate_FolderCannotBeWritten_Fails(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, os.Chmod(folder, 0o500))
	probe := os.WriteFile(filepath.Join(folder, "probe"), nil, 0o600)
	if probe == nil {
		t.Skip("this account writes wherever it wants")
	}

	_, _, err := recording.Create(folder, "_execute", "one", half)

	assert.ErrorContains(t, err, "recording: label")
}

func TestLoad_LabelIsUnreadable_Fails(
	t *testing.T,
) {
	folder := t.TempDir()
	create(t, folder, "one")
	require.NoError(t, os.WriteFile(filepath.Join(folder, "_execute.json"), []byte("{"), 0o600))

	_, err := recording.Load(folder, "_execute", half)

	require.ErrorContains(t, err, "recording: label")
	assert.NotErrorIs(t, err, recording.ErrNoFile)
}

func TestLoad_LabelIsMissing_IsNoFile(
	t *testing.T,
) {
	folder := t.TempDir()
	create(t, folder, "one")
	require.NoError(t, os.Remove(filepath.Join(folder, "_execute.json")))

	_, err := recording.Load(folder, "_execute", half)

	assert.ErrorIs(t, err, recording.ErrNoFile)
}

func TestTick_LabelCannotBeWritten_StillKeepsTheLimit(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, os.Remove(filepath.Join(folder, "_execute.json")))
	require.NoError(t, os.Mkdir(filepath.Join(folder, "_execute.json"), 0o700))
	write(t, file, "0123456789ab")

	require.ErrorContains(t, rec.Tick(), "recording: label")

	assert.Equal(t, recording.Kept{Run: "one", Text: []byte("23456789ab"), Next: 12, Dropped: true}, kept(t, rec))
}
