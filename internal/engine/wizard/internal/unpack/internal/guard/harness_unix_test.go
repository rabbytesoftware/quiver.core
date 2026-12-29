//go:build !windows

package guard_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func holdOpen(
	t *testing.T,
	path string,
) (whoReplacesItIsTold error) {
	t.Helper()
	held, err := os.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, held.Close()) })
	return nil
}
