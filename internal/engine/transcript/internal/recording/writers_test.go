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
	assert.Equal(t, []string{"one"}, recording.Written(folder))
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
	assert.Empty(t, recording.Written(folder))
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

	assert.Empty(t, recording.Written(folder))
}
