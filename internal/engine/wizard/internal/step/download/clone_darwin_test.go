package download

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClone_NeverWritesOverAFile(
	t *testing.T,
) {
	folder := t.TempDir()
	from, to := filepath.Join(folder, "from"), filepath.Join(folder, "to")
	require.NoError(t, os.WriteFile(from, []byte("new"), 0o600))
	require.NoError(t, os.WriteFile(to, []byte("old"), 0o600))

	require.ErrorIs(t, clone(from, to), os.ErrExist)

	kept, err := os.ReadFile(to)
	require.NoError(t, err)
	assert.Equal(t, "old", string(kept))
}
