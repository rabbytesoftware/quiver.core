package nested_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/nested"
)

func makeFiles(
	t *testing.T,
	dir string,
	files ...string,
) {
	t.Helper()
	for _, file := range files {
		path := filepath.Join(dir, filepath.FromSlash(file))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}
}

func filesIn(
	t *testing.T,
	dir string,
) []string {
	t.Helper()
	found := []string{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		found = append(found, filepath.ToSlash(rel))
		return err
	})
	require.NoError(t, err)
	return found
}

func isNote(
	name string,
) bool {
	return name == "note"
}

func TestIn(
	t *testing.T,
) {
	recorded := []string{"h/u/r@Release/1", "h/u/r@release/1/2", "h/u/r@release", "h/u/r@release-2/1", "h/u/r@stable"}

	assert.Equal(t, nested.Inside{"1", "1/2"}, nested.In("h/u/r@release", recorded))
	assert.Equal(t, nested.Inside{}, nested.In("h/u/r@stable", recorded))
}

func TestInside_Outermost(
	t *testing.T,
) {
	inside := nested.Inside{"1/2", "1", "2/3", "1/2/4"}

	assert.Equal(t, nested.Inside{"1", "2/3"}, inside.Outermost())
}

func TestInside_HasOthers(
	t *testing.T,
) {
	tests := []struct {
		name   string
		inside nested.Inside
		files  []string
		want   bool
	}{
		{name: "nothing at all"},
		{name: "only what is ignored", files: []string{"note"}},
		{name: "only recorded folders", inside: nested.Inside{"1", "a/b"}, files: []string{"1/save", "a/b/save", "a/note"}},
		{name: "a file beside them", inside: nested.Inside{"1"}, files: []string{"1/save", "save"}, want: true},
		{name: "a file on the way to one", inside: nested.Inside{"a/b"}, files: []string{"a/b/save", "a/save"}, want: true},
		{name: "a folder beside them", inside: nested.Inside{"1"}, files: []string{"1/save", "2/save"}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeFiles(t, dir, tt.files...)

			got, err := tt.inside.HasOthers(dir, isNote)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestInside_HasOthers_FolderThatIsNone(
	t *testing.T,
) {
	dir := t.TempDir()
	makeFiles(t, dir, "file", "a")

	missing, err := nested.Inside{}.HasOthers(filepath.Join(dir, "missing"), isNote)
	require.NoError(t, err)
	assert.False(t, missing)
	_, err = nested.Inside{}.HasOthers(filepath.Join(dir, "file"), isNote)
	require.ErrorContains(t, err, "look into folder")
	_, err = nested.Inside{"a/b"}.HasOthers(dir, func(name string) bool { return name == "file" })
	require.ErrorContains(t, err, "look into folder")
}

func TestInside_RemoveOthers(
	t *testing.T,
) {
	files := []string{"1/save", "a/b/save", "a/other/save", "a/save", "save", "2/save"}
	tests := []struct {
		name   string
		inside nested.Inside
		want   []string
	}{
		{name: "everything but the recorded folders", inside: nested.Inside{"1", "a/b"}, want: []string{"1/save", "a/b/save"}},
		{name: "another spelling is kept too", inside: nested.Inside{"A/B"}, want: []string{"a/b/save"}},
		{name: "a recorded folder that is not on disk", inside: nested.Inside{"9/9"}, want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeFiles(t, dir, files...)

			require.NoError(t, tt.inside.RemoveOthers(dir))

			assert.Equal(t, tt.want, filesIn(t, dir))
		})
	}
}

func TestInside_RemoveOthers_NothingRecorded_RemovesTheFolder(
	t *testing.T,
) {
	dir := filepath.Join(t.TempDir(), "r@release")
	makeFiles(t, dir, "save", "1/save")

	require.NoError(t, nested.Inside{}.RemoveOthers(dir))
	require.NoError(t, nested.Inside{"1"}.RemoveOthers(dir))

	assert.NoDirExists(t, dir)
}

func TestInside_RemoveOthers_LinkOnTheWay_IsLeftAlone(
	t *testing.T,
) {
	dir, drive := t.TempDir(), t.TempDir()
	makeFiles(t, drive, "b/save", "save")
	if err := os.Symlink(drive, filepath.Join(dir, "a")); err != nil {
		t.Skipf("this machine makes no links: %v", err)
	}

	require.NoError(t, nested.Inside{"a/b"}.RemoveOthers(dir))

	assert.Equal(t, []string{"b/save", "save"}, filesIn(t, drive))
}
