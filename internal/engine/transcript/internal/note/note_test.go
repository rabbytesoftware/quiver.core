package note_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/note"
)

type page struct {
	Run string `json:"run"`
}

func open(
	t *testing.T,
) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func TestWrite_Again_ReplacesTheWholeNote(
	t *testing.T,
) {
	root := open(t)

	require.NoError(t, note.Write(root, "a.json", page{Run: "a long name"}))
	require.NoError(t, note.Write(root, "a.json", page{Run: "b"}))

	got, err := note.Read[page](root, "a.json")
	require.NoError(t, err)
	assert.Equal(t, page{Run: "b"}, got)
	assert.NoFileExists(t, filepath.Join(root.Name(), "a.json.new"))
}

func TestWrite_CannotBeWritten_KeepsWhatWasThere(
	t *testing.T,
) {
	root := open(t)
	require.NoError(t, note.Write(root, "a.json", page{Run: "a"}))
	require.NoError(t, root.Mkdir("a.json.new", 0o700))

	require.ErrorContains(t, note.Write(root, "a.json", page{Run: "b"}), "note: write a.json")

	got, err := note.Read[page](root, "a.json")
	require.NoError(t, err)
	assert.Equal(t, page{Run: "a"}, got)
	assert.ErrorContains(t, note.Write(root, "b.json", func() {}), "note: write b.json")
}

func TestRead_NothingReadable_SaysSo(
	t *testing.T,
) {
	root := open(t)

	_, err := note.Read[page](root, "a.json")
	require.ErrorIs(t, err, fs.ErrNotExist)

	require.NoError(t, root.WriteFile("a.json", []byte("{"), 0o600))
	_, err = note.Read[page](root, "a.json")
	assert.ErrorContains(t, err, "note: read a.json")
}
