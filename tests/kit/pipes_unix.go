//go:build integration && (darwin || linux)

package kit

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func Pipes(
	t *testing.T,
	names ...string,
) string {
	t.Helper()
	folder := t.TempDir()
	for _, name := range names {
		require.NoError(t, syscall.Mkfifo(filepath.Join(folder, name), 0o600))
	}
	return folder
}
