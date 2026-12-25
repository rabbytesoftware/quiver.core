package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

var writers = []domainRuntime.ProcessID{{PID: 1, Birth: "born"}, {PID: 2, Birth: "born"}}

func nobodyRuns(
	domainRuntime.ProcessID,
) bool {
	return false
}

func TestNoteWriters_OnesThatStillRun_StayNoted(
	t *testing.T,
) {
	rec, _ := create(t, t.TempDir(), "one")
	require.NoError(t, rec.NoteWriters(writers, nobodyRuns))
	third := domainRuntime.ProcessID{PID: 3, Birth: "born"}

	require.NoError(t, rec.NoteWriters([]domainRuntime.ProcessID{third}, func(
		process domainRuntime.ProcessID,
	) bool {
		return process == writers[1]
	}))

	assert.Equal(t, []domainRuntime.ProcessID{third, writers[1]}, rec.Writers())
}

func TestNoteWriters_AreKnownAfterwardsAndATrimLeavesThem(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, rec.NoteWriters(writers, nobodyRuns))
	write(t, file, "0123456789ab")
	tick(t, rec)

	again, err := recording.Load(folder, "one", half)

	require.NoError(t, err)
	assert.Equal(t, writers, rec.Writers())
	assert.Equal(t, writers, again.Writers())
	assert.True(t, last(t, again, everything).Truncated)
	assertWritten(t, []string{"one"}, folder)
}

func TestNoteWriters_TheSameAgain_WritesNothing(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, _ := create(t, folder, "one")
	require.NoError(t, rec.NoteWriters(writers, nobodyRuns))
	require.NoError(t, os.Remove(filepath.Join(folder, "one.json")))

	require.NoError(t, rec.NoteWriters(writers, nobodyRuns))

	assert.NoFileExists(t, filepath.Join(folder, "one.json"))
}

func TestNoteWriters_FolderIsGone_SaysSo(
	t *testing.T,
) {
	folder := filepath.Join(t.TempDir(), "gone")
	require.NoError(t, os.Mkdir(folder, 0o700))
	rec, file := create(t, folder, "one")
	require.NoError(t, file.Close())
	require.NoError(t, os.RemoveAll(folder))

	require.ErrorIs(t, rec.NoteWriters(writers, nobodyRuns), recording.ErrNoFile)
	_, err := recording.Written(folder)
	assert.ErrorContains(t, err, "recording: folder")
}

func TestNoteWriters_CannotBeWritten_TriesAgainWithTheSameList(
	t *testing.T,
) {
	folder := t.TempDir()
	obstacle := filepath.Join(folder, "one.json.new")
	rec, _ := create(t, folder, "one")
	require.NoError(t, os.Mkdir(obstacle, 0o700))

	require.ErrorContains(t, rec.NoteWriters(writers, nobodyRuns), "recording: writers")
	assert.Empty(t, rec.Writers())
	require.NoError(t, os.Remove(obstacle))
	require.NoError(t, rec.NoteWriters(writers, nobodyRuns))

	assert.Equal(t, writers, rec.Writers())
	assertWritten(t, []string{"one"}, folder)
}

func assertWritten(
	t *testing.T,
	want []string,
	folder string,
) {
	t.Helper()
	runs, err := recording.Written(folder)
	require.NoError(t, err)
	assert.Equal(t, want, runs)
}

func TestWritten_OthersAreNotNamed(
	t *testing.T,
) {
	folder := t.TempDir()
	for name, text := range map[string]string{
		"latest.json": `{"run":"one"}`,
		"one.json":    `{"run":"one"}`,
		"two.json":    `{`,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600))
	}

	runs, err := recording.Written(folder)
	require.ErrorContains(t, err, "note: read two.json")
	assert.Empty(t, runs)
}

func TestWritten_FolderHasTheSignsOfAPattern_IsFoundAllTheSame(
	t *testing.T,
) {
	folder := filepath.Join(t.TempDir(), "a[b")
	require.NoError(t, os.Mkdir(folder, 0o700))
	rec, _ := create(t, folder, "one")
	require.NoError(t, rec.NoteWriters(writers, nobodyRuns))

	assertWritten(t, []string{"one"}, folder)
}
