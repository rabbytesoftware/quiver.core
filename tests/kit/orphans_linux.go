//go:build integration && linux

package kit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

const (
	takesOrphans  = 1
	leavesOrphans = 0
)

func CollectOrphans(
	t *testing.T,
) (collect func(pid int)) {
	t.Helper()
	require.NoError(t, unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, takesOrphans, 0, 0, 0))
	t.Cleanup(func() { assert.NoError(t, unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, leavesOrphans, 0, 0, 0)) })
	return func(pid int) {
		_, err := unix.Wait4(pid, nil, 0, nil)
		require.NoError(t, err)
	}
}
