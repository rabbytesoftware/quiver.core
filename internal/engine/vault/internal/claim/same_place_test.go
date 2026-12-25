package claim_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/claim"
)

func makeFolder(
	t *testing.T,
	path string,
) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(path, 0o700))
	return path
}

func makeLink(
	t *testing.T,
	folder string,
	link string,
) string {
	t.Helper()
	if err := os.Symlink(folder, link); err != nil {
		t.Skipf("this machine makes no links: %v", err)
	}
	return link
}

func isCaseInsensitive(
	t *testing.T,
) bool {
	t.Helper()
	dir := makeFolder(t, filepath.Join(t.TempDir(), "Probe"))
	_, err := os.Stat(filepath.Join(filepath.Dir(dir), "probe"))
	return err == nil
}

func TestSamePlace(
	t *testing.T,
) {
	root := t.TempDir()
	there := makeFolder(t, filepath.Join(root, "r@v1"))
	other := makeFolder(t, filepath.Join(root, "r@v2"))
	tests := []struct {
		name  string
		path  string
		other string
		want  bool
	}{
		{name: "one name", path: there, other: there, want: true},
		{name: "two folders", path: there, other: other},
		{name: "one of them isn't there", path: there, other: filepath.Join(root, "r@v3")},
		{name: "names that differ in case, as the disk sees them", path: there, other: filepath.Join(root, "R@V1"), want: isCaseInsensitive(t)},
		{name: "neither is there, and they may be one", path: filepath.Join(root, "x"), other: filepath.Join(root, "X"), want: true},
		{name: "neither is there", path: filepath.Join(root, "x"), other: filepath.Join(root, "y")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, claim.SamePlace(tt.path, tt.other))
			assert.Equal(t, tt.want, claim.SamePlace(tt.other, tt.path))
		})
	}
}

func TestSamePlace_Link_IsTheFolderItPointsTo(
	t *testing.T,
) {
	drive := makeFolder(t, filepath.Join(t.TempDir(), "drive"))
	link := makeLink(t, drive, filepath.Join(t.TempDir(), "r@v1"))

	assert.True(t, claim.SamePlace(link, drive))
}

func TestSamePlace_FolderThatCannotBeLookedInto_CountsBySpelling(
	t *testing.T,
) {
	if os.Geteuid() <= 0 {
		t.Skip("this user may read every folder")
	}
	closed := makeFolder(t, filepath.Join(t.TempDir(), "closed"))
	path := makeFolder(t, filepath.Join(closed, "r@v1"))
	require.NoError(t, os.Chmod(closed, 0o000))
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })

	assert.True(t, claim.SamePlace(path, filepath.Join(closed, strings.ToUpper("r@v1"))))
	assert.False(t, claim.SamePlace(path, filepath.Join(closed, "r@v2")))
}
