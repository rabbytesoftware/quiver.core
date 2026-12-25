package recording_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

const half = 10

var everything = recording.Part{To: math.MaxInt64, Lines: 1000, Bytes: 2 * half}

func create(
	t *testing.T,
	folder string,
	run string,
) (recording.Recording, *os.File) {
	t.Helper()
	rec, file, err := recording.Create(folder, run, half)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	return rec, file
}

func write(
	t *testing.T,
	file *os.File,
	text string,
) {
	t.Helper()
	_, err := file.WriteString(text)
	require.NoError(t, err)
}

func emptyByPath(
	t *testing.T,
	rec recording.Recording,
) {
	t.Helper()
	require.NoError(t, os.Truncate(filepath.Join(rec.Folder(), "one.log"), 0))
}

func last(
	t *testing.T,
	rec recording.Recording,
	part recording.Part,
) recording.Kept {
	t.Helper()
	got, err := rec.Last(part)
	require.NoError(t, err)
	return got
}

func tick(
	t *testing.T,
	rec recording.Recording,
) {
	t.Helper()
	_, err := rec.Tick()
	require.NoError(t, err)
}

func put(
	t *testing.T,
	folder string,
	name string,
	text string,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600))
}

func inTheWay(
	t *testing.T,
	folder string,
	name string,
) (mend func()) {
	t.Helper()
	path := filepath.Join(folder, name)
	require.NoError(t, os.MkdirAll(filepath.Join(path, "inside"), 0o700))
	return func() { require.NoError(t, os.RemoveAll(path)) }
}

func filesIn(
	t *testing.T,
	folder string,
) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	found := make(map[string]string, len(entries))
	for _, entry := range entries {
		text, err := os.ReadFile(filepath.Join(folder, entry.Name()))
		require.NoError(t, err)
		found[entry.Name()] = string(text)
	}
	return found
}

func remove(
	t *testing.T,
	rec recording.Recording,
) {
	t.Helper()
	isGone, err := rec.RemoveUnwritten(nobodyRuns)
	require.NoError(t, err)
	assert.True(t, isGone)
}
