package flock_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock/internal/flock"
)

func open(
	t *testing.T,
	path string,
) *os.File {
	t.Helper()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func TestTry_IsTakenByOneAtATime(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "core.lock")
	first, second := open(t, path), open(t, path)

	taken, err := flock.Try(first)
	require.NoError(t, err)
	assert.True(t, taken)
	taken, err = flock.Try(second)
	require.NoError(t, err)
	assert.False(t, taken)

	require.NoError(t, first.Close())
	taken, err = flock.Try(second)
	require.NoError(t, err)
	assert.True(t, taken)
}
