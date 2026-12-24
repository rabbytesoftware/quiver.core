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

func TestNoteWriters_AreKnownAfterwardsWithWhetherTextWasDropped(
	t *testing.T,
) {
	folder := t.TempDir()
	rec, file := create(t, folder, "one")
	require.NoError(t, rec.NoteWriters(writers))
	write(t, file, "0123456789ab")
	require.NoError(t, rec.Tick())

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
	require.NoError(t, rec.NoteWriters(writers))
	require.NoError(t, os.Remove(filepath.Join(folder, "one.json")))

	require.NoError(t, rec.NoteWriters(writers))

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

	require.ErrorContains(t, rec.NoteWriters(writers), "recording: folder")
	_, err := recording.Written(folder)
	assert.ErrorContains(t, err, "recording: folder")
}

func TestNoteWriters_CannotBeWritten_TriesAgainWithTheSameList(
	t *testing.T,
) {
	folder := t.TempDir()
	inTheWay := filepath.Join(folder, "one.json.new")
	rec, _ := create(t, folder, "one")
	require.NoError(t, os.Mkdir(inTheWay, 0o700))

	require.ErrorContains(t, rec.NoteWriters(writers), "recording: writers")
	assert.Empty(t, rec.Writers())
	require.NoError(t, os.Remove(inTheWay))
	require.NoError(t, rec.NoteWriters(writers))

	assert.Equal(t, writers, rec.Writers())
	assertWritten(t, []string{"one"}, folder)
}

func TestNoteWriters_LabelCouldNotBeWrittenBefore_SaysThatTextWasDropped(
	t *testing.T,
) {
	folder := t.TempDir()
	inTheWay := filepath.Join(folder, "one.json.new")
	rec, file := create(t, folder, "one")
	require.NoError(t, os.Mkdir(inTheWay, 0o700))
	write(t, file, "0123456789ab")
	require.ErrorContains(t, rec.Tick(), "recording: dropped")
	require.NoError(t, os.Remove(inTheWay))

	require.NoError(t, rec.NoteWriters(writers))

	again, err := recording.Load(folder, "one", half)
	require.NoError(t, err)
	assert.Equal(t, recording.Kept{Text: []byte("23456789ab"), Next: 10, Truncated: true}, last(t, again, everything))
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
		"one.json":    `{"dropped":true}`,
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
	require.NoError(t, rec.NoteWriters(writers))

	assertWritten(t, []string{"one"}, folder)
}
