package download

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeal_IsReadBackAsItWasWritten(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(path, []byte("tool"), 0o600))
	info, err := os.Stat(path)
	require.NoError(t, err)
	written := newSeal("job c1", info, []string{firstPlace})

	require.NoError(t, written.writeFor(path))
	kept, err := sealAt(path)

	require.NoError(t, err)
	assert.Equal(t, written, kept)
	assert.True(t, kept.fits("job c1", info))
	assert.False(t, kept.fits("job c2", info))
}

func TestSealAt_NoSealOrSomethingElse(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "file")
	_, err := sealAt(path)
	require.ErrorIs(t, err, fs.ErrNotExist)

	require.NoError(t, os.WriteFile(path+sealSuffix, []byte("12 34"), 0o600))
	_, err = sealAt(path)
	require.Error(t, err)
}
