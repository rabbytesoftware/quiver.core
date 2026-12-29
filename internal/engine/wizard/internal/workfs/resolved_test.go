package workfs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAllResolved_GoThroughLinksAndKeepWhatIsMissing(
	t *testing.T,
) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	folder, link := filepath.Join(root, "folder"), filepath.Join(root, "link")
	require.NoError(t, os.Mkdir(folder, 0o700))
	if err := os.Symlink(folder, link); err != nil {
		t.Skipf("this system makes no links: %v", err)
	}
	missing := filepath.Join(root, "missing")

	got := AllResolved([]string{link, folder, missing + string(filepath.Separator)})

	assert.Equal(t, []string{folder, folder, missing}, got)
	assert.Nil(t, AllResolved(nil))
}
