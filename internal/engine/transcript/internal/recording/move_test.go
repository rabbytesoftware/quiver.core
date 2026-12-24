package recording_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

	remove(t, rec)
	remove(t, rec)

	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, left)
	require.NoError(t, os.Remove(folder))
	remove(t, rec)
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
	_, err := rec.RemoveUnwritten(nobodyRuns)
	require.ErrorIs(t, err, os.ErrPermission)
	require.NoError(t, os.Chmod(folder, 0o700))

	tick(t, rec)

	assert.Equal(t, map[string]string{"one.log": "", "one.old": "23456789ab"}, filesIn(t, folder))
	remove(t, rec)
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
	assert.Equal(t, map[string]string{"one.log": "", "one.old-1-2": "23456789ab"}, filesIn(t, to))
	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 12, Truncated: true}, last(t, rec, everything))

	remove(t, rec)
	assert.Empty(t, filesIn(t, to))
}

func TestRemoveUnwritten_SomebodyStillPrints_KeepsIt(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, _ := create(t, folder, "one")
	require.NoError(t, rec.NoteWriters(writers, nobodyRuns))

	isGone, err := rec.RemoveUnwritten(func(
		process domainRuntime.ProcessID,
	) bool {
		return process == writers[1]
	})

	require.NoError(t, err)
	assert.False(t, isGone)
	assert.FileExists(t, filepath.Join(folder, "one.log"))
}

func TestRemoveUnwritten_ANoteIsBeingTaken_WaitsForNobody(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, _ := create(t, folder, "one")
	require.NoError(t, rec.NoteWriters(writers[:1], nobodyRuns))
	var isGone bool
	var err error

	require.NoError(t, rec.NoteWriters(writers[1:], func(
		domainRuntime.ProcessID,
	) bool {
		isGone, err = rec.RemoveUnwritten(nobodyRuns)
		return false
	}))

	require.NoError(t, err)
	assert.False(t, isGone)
	assert.Equal(t, writers[1:], rec.Writers())
	remove(t, rec)
}
