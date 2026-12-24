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

func contentOf(
	t *testing.T,
	folder string,
) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	files := make(map[string]string, len(entries))
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(folder, entry.Name()))
		require.NoError(t, err)
		files[entry.Name()] = string(content)
	}
	return files
}

func TestMove_WhereNothingCanBeLinked_OneFolderIsWholeAtEveryMoment(
	t *testing.T,
) {
	from, to := t.TempDir(), t.TempDir()
	rec, file := create(t, from, "one")
	write(t, file, "0123456789a")
	require.NoError(t, rec.Tick())
	write(t, file, "bc")
	whole := contentOf(t, from)
	require.Len(t, whole, 3)
	recording.WithoutLinks(rec, func(
		old string,
		next string,
	) error {
		assert.Equal(t, whole, contentOf(t, from), "Core ends before the current file moves")
		assert.NoFileExists(t, next)
		require.NoError(t, os.Rename(old, next))
		assert.Equal(t, whole, contentOf(t, to), "Core ends after it")
		return nil
	})

	require.NoError(t, rec.Move(to))
	write(t, file, "d")
	require.NoError(t, file.Close())

	assert.Empty(t, contentOf(t, from))
	assert.Equal(t, recording.Kept{Text: []byte("123456789abcd"), Next: 14, Truncated: true}, last(t, rec, everything))
}

func TestMove_NeitherLinkedNorRenamed_StaysWhereItWas(
	t *testing.T,
) {
	from, to := t.TempDir(), t.TempDir()
	rec, file := create(t, from, "one")
	write(t, file, "0123456789a")
	require.NoError(t, rec.Tick())
	require.NoError(t, file.Close())
	whole := contentOf(t, from)
	recording.WithoutLinks(rec, func(
		string,
		string,
	) error {
		return assert.AnError
	})

	require.ErrorIs(t, rec.Move(to), assert.AnError)

	assert.Equal(t, from, rec.Folder())
	assert.Equal(t, whole, contentOf(t, from))
	assert.Empty(t, contentOf(t, to))
}

func TestMove_ACopyThatBreaksOff_LeavesNothingBehind(
	t *testing.T,
) {
	from, to := t.TempDir(), t.TempDir()
	rec, file := create(t, from, "one")
	write(t, file, "0123456789a")
	require.NoError(t, rec.Tick())
	require.NoError(t, file.Close())
	recording.WithoutLinks(rec, os.Rename)
	label := filepath.Join(from, "one.json")
	require.NoError(t, os.RemoveAll(label))
	require.NoError(t, os.Mkdir(label, 0o700), "a folder opens like a file and can't be read like one")

	require.Error(t, rec.Move(to))

	left, err := os.ReadDir(to)
	require.NoError(t, err)
	assert.Empty(t, left)
	assert.Equal(t, from, rec.Folder())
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
