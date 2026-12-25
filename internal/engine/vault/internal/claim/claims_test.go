package claim_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/claim"
)

func makeFiles(
	t *testing.T,
	root string,
	names ...string,
) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(root, filepath.FromSlash(name))
		makeFolder(t, filepath.Dir(path))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}
}

func filesIn(
	t *testing.T,
	root string,
) []string {
	t.Helper()
	files := []string{}
	require.NoError(t, fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, path)
		}
		return err
	}))
	return files
}

func under(
	root string,
	names ...string,
) claim.Claims {
	claims := make(claim.Claims, len(names))
	for i, name := range names {
		claims[i] = filepath.Join(root, filepath.FromSlash(name))
	}
	return claims
}

func TestOnDisk(
	t *testing.T,
) {
	root := t.TempDir()
	makeFiles(t, root, "a/file")

	got := claim.OnDisk(under(root, "a", "a/file", "a/file/below", "b"))

	assert.Equal(t, under(root, "a", "a/file"), got)
}

func TestClaims_TakeAndHold(
	t *testing.T,
) {
	root := t.TempDir()
	makeFiles(t, root, "a/b/c/file", "d/file")
	claims := under(root, "a/b")
	tests := []struct {
		path      string
		wantTaken bool
		wantHeld  bool
	}{
		{path: "a"},
		{path: "a/b", wantTaken: true},
		{path: "a/b/c", wantHeld: true},
		{path: "d"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			path := under(root, tt.path)[0]

			assert.Equal(t, tt.wantTaken, claims.Includes(path))
			assert.Equal(t, tt.wantHeld, claims.Covers(path))
		})
	}
}

func TestClaims_Inside(
	t *testing.T,
) {
	root := t.TempDir()
	makeFiles(t, root, "a/b/file", "c/file")
	claims := under(root, "a", "a/b", "c")

	assert.Equal(t, under(root, "a/b"), claims.Inside(filepath.Join(root, "a")))
	assert.Equal(t, claims, claims.Inside(root))
}

func TestClaims_RemoveOthers(
	t *testing.T,
) {
	files := []string{"1/save", "2/save", "a/b/save", "a/other/save", "a/save", "save"}
	tests := []struct {
		name   string
		claims []string
		want   []string
	}{
		{name: "everything but the claimed folders", claims: []string{"1", "a/b"}, want: []string{"1/save", "a/b/save"}},
		{name: "a claimed folder that isn't there", claims: []string{"9/9"}, want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			makeFiles(t, dir, files...)

			require.NoError(t, under(dir, tt.claims...).RemoveOthers(dir))

			assert.Equal(t, tt.want, filesIn(t, dir))
		})
	}
}

func TestClaims_RemoveOthers_AnotherSpelling_IsKeptWhereTheDiskSeesOne(
	t *testing.T,
) {
	dir := t.TempDir()
	makeFiles(t, dir, "a/b/save")
	want := map[bool][]string{true: {"a/b/save"}, false: {}}[isCaseInsensitive(t)]

	require.NoError(t, under(dir, "A/B").RemoveOthers(dir))

	assert.Equal(t, want, filesIn(t, dir))
}

func TestClaims_RemoveOthers_NothingInside_RemovesTheFolder(
	t *testing.T,
) {
	dir := filepath.Join(t.TempDir(), "r@release")
	makeFiles(t, dir, "save", "1/save")

	require.NoError(t, claim.Claims{}.RemoveOthers(dir))
	require.NoError(t, claim.Claims{}.RemoveOthers(dir))

	assert.NoDirExists(t, dir)
}

func TestClaims_RemoveOthers_FolderGone_IsAnError(
	t *testing.T,
) {
	dir := filepath.Join(t.TempDir(), "r@release")

	err := under(dir, "1").RemoveOthers(dir)

	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestClaims_RemoveOthers_LinkOnTheWay_IsLeftAlone(
	t *testing.T,
) {
	dir, drive := t.TempDir(), t.TempDir()
	makeFiles(t, drive, "b/save", "save")
	makeLink(t, drive, filepath.Join(dir, "a"))

	require.NoError(t, under(dir, "a/b").RemoveOthers(dir))

	assert.Equal(t, []string{"b/save", "save"}, filesIn(t, drive))
}
