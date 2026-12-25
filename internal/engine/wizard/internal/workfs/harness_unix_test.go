//go:build !windows

package workfs

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func holdInItsFolder(
	t *testing.T,
	path string,
) (whoMovesTheFolderIsTold error) {
	t.Helper()
	held, err := os.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, held.Close()) })
	return nil
}
