package ownership

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

func TestRemoveClaimed(
	t *testing.T,
) {
	dir := t.TempDir()
	gone, kept := filepath.Join(dir, "gone"), filepath.Join(dir, "kept")
	mocks.WriteFile(t, filepath.Join(gone, "file"), "x", 0o600)
	mocks.WriteFile(t, kept, "x", 0o600)

	require.NoError(t, RemoveClaimed([]string{gone, kept}, map[string]bool{kept: true}))

	assert.NoDirExists(t, gone)
	assert.FileExists(t, kept)
	assert.Error(t, RemoveClaimed([]string{dir + "/."}, nil))
}
