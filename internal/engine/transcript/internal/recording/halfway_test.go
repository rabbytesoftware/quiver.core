package recording_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func TestIsHalfMoved_OnlyTheSameFileUnderBothNames(
	t *testing.T,
) {
	tests := map[string]struct {
		place func(
			from string,
			to string,
		) error
		want bool
	}{
		"nothing is there":           {place: func(string, string) error { return nil }},
		"a file with the same text":  {place: func(_, to string) error { return os.WriteFile(to, []byte("text"), 0o600) }},
		"the file that is moving":    {place: os.Link, want: true},
		"it is there and not before": {place: os.Rename},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			from, to := t.TempDir(), t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(from, "one.log"), []byte("text"), 0o600))
			require.NoError(t, tt.place(filepath.Join(from, "one.log"), filepath.Join(to, "one.log")))

			assert.Equal(t, tt.want, recording.IsHalfMoved("one", from, to))
		})
	}
}

func TestFilesIn_CountsThoseOfTheRun(
	t *testing.T,
) {
	folder := t.TempDir()
	for _, name := range []string{"one.log", "one.json", "two.old", "latest.json"} {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), nil, 0o600))
	}

	assert.Equal(t, 2, recording.FilesIn(folder, "one"))
	assert.Equal(t, 1, recording.FilesIn(folder, "two"))
	assert.Equal(t, 0, recording.FilesIn(folder, "three"))
}

func TestMove_AFileThatIsLinkedAlready_GoesOnFromThere(
	t *testing.T,
) {
	from, to := t.TempDir(), t.TempDir()
	rec, file := create(t, from, "one")
	write(t, file, "0123456789a")
	_, err := rec.Tick()
	require.NoError(t, err)
	write(t, file, "bc")
	require.NoError(t, os.Link(filepath.Join(from, "one.log"), filepath.Join(to, "one.log")))

	require.NoError(t, rec.Move(to))
	write(t, file, "d")

	assert.Empty(t, contentOf(t, from))
	assert.Equal(t, recording.Kept{Text: []byte("123456789abcd"), Next: 14, Truncated: true}, last(t, rec, everything))
}

func TestMove_AFileOfAStranger_IsLeftAlone(
	t *testing.T,
) {
	from, to := t.TempDir(), t.TempDir()
	rec, file := create(t, from, "one")
	write(t, file, "ours")
	require.NoError(t, os.WriteFile(filepath.Join(to, "one.log"), []byte("theirs"), 0o600))

	require.ErrorIs(t, rec.Move(to), os.ErrExist)

	assert.Equal(t, map[string]string{"one.log": "ours"}, contentOf(t, from))
	assert.Equal(t, map[string]string{"one.log": "theirs"}, contentOf(t, to))
}
