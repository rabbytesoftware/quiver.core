package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestMove_GoesOnInTheNewFolder(
	t *testing.T,
) {
	from, to := t.TempDir(), t.TempDir()
	rec, file := create(t, from, "one")
	write(t, file, "0123456789a")
	require.NoError(t, rec.Tick())
	require.NoError(t, file.Close())

	require.NoError(t, rec.Move(to))

	assert.Equal(t, to, rec.Folder())
	assert.Equal(t, recording.Kept{Text: []byte("123456789a"), Next: 11, Truncated: true}, last(t, rec, everything))
	left, err := os.ReadDir(from)
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestMove_CannotBeDone_StaysWhereItWas(
	t *testing.T,
) {
	from, to := t.TempDir(), t.TempDir()
	rec, file := create(t, from, "one")
	write(t, file, "0123456789a")
	require.NoError(t, rec.Tick())
	write(t, file, "b")
	require.NoError(t, file.Close())
	require.NoError(t, os.MkdirAll(filepath.Join(to, "one.old", "inside"), 0o700))

	require.ErrorContains(t, rec.Move(to), "recording: move")

	assert.Equal(t, from, rec.Folder())
	_, err := rec.Last(everything)
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(from, "one.log"))
	assert.DirExists(t, filepath.Join(to, "one.old", "inside"), "what was there before stays there")
}

func TestRemove_TakesEveryFile(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	write(t, file, "0123456789a")
	require.NoError(t, rec.Tick())
	require.NoError(t, file.Close())

	require.NoError(t, rec.Remove())
	require.NoError(t, rec.Remove())

	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, left)
	require.NoError(t, os.Remove(folder))
	assert.NoError(t, rec.Remove())
}

func TestRemove_ATickThatWasUnderWay_WritesNothingAgain(
	t *testing.T,
) {
	folder := t.TempDir()
	inTheWay := filepath.Join(folder, "one.json.new")
	rec, file := create(t, folder, "one")
	require.NoError(t, os.Mkdir(inTheWay, 0o700))
	write(t, file, "0123456789ab")
	require.Error(t, rec.Tick())
	require.NoError(t, os.Remove(inTheWay))
	require.NoError(t, file.Close())
	require.NoError(t, rec.Remove())

	require.NoError(t, rec.Tick())

	assert.NoFileExists(t, filepath.Join(folder, "one.json"))
}
