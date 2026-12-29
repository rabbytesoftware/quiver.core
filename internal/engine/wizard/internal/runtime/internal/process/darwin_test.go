//go:build darwin

package process

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAwaitFirst_LeavesTheEndToWhoStartedIt(
	t *testing.T,
) {
	cmd := exec.Command("sh", "-c", "exit 3")
	require.NoError(t, cmd.Start())

	require.NoError(t, awaitFirst(cmd.Process.Pid))

	assert.True(t, hasEnded(cmd.Process.Pid), "the list shows it too")
	require.Error(t, cmd.Wait())
	assert.Equal(t, 3, cmd.ProcessState.ExitCode())
	assert.NoError(t, awaitFirst(cmd.Process.Pid), "who is gone has ended")
}
