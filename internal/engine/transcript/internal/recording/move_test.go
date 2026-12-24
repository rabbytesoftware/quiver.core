package recording_test

import (
	"os"
	"path/filepath"
	"runtime"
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
	tick(t, rec)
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
	tick(t, rec)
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
	tick(t, rec)
	require.NoError(t, file.Close())

	require.NoError(t, rec.Remove())
	require.NoError(t, rec.Remove())

	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, left)
	require.NoError(t, os.Remove(folder))
	assert.NoError(t, rec.Remove())
}

func TestRemove_TheFileCannotGoYet_IsStillTrimmed(
	t *testing.T,
) {
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("a folder's rights forbid nothing here")
	}
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	write(t, file, "0123456789ab")
	require.NoError(t, os.Chmod(folder, 0o500))
	require.ErrorIs(t, rec.Remove(), os.ErrPermission)
	require.NoError(t, os.Chmod(folder, 0o700))

	tick(t, rec)

	assert.Equal(t, map[string]string{"one.log": "", "one.old": "23456789ab"}, filesIn(t, folder))
	require.NoError(t, rec.Remove())
	tick(t, rec)
	assert.Empty(t, filesIn(t, folder))
}

func TestMoveAndRemove_AnOlderHalfThatWaitsForItsName_GoesAlong(
	t *testing.T,
) {
	from, to := t.TempDir(), t.TempDir()
	rec, file := create(t, from, "one")
	write(t, file, "0123456789ab")
	mend := inTheWay(t, from, "one.old")
	_, err := rec.Tick()
	require.Error(t, err)
	mend()

	require.NoError(t, rec.Move(to))
	assert.Equal(t, map[string]string{"one.log": "", "one.old-2": "23456789ab"}, filesIn(t, to))
	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true}, last(t, rec, everything))

	require.NoError(t, rec.Remove())
	assert.Empty(t, filesIn(t, to))
}
