//go:build linux

package process

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestAwaitFirst_LeavesTheEndToWhoStartedIt(
	t *testing.T,
) {
	cmd := exec.Command("sh", "-c", "exit 3")
	require.NoError(t, cmd.Start())

	require.NoError(t, awaitFirst(cmd.Process.Pid))
	require.NoError(t, awaitFirst(cmd.Process.Pid))

	require.Error(t, cmd.Wait())
	assert.Equal(t, 3, cmd.ProcessState.ExitCode())
}

func TestAwaitFirst_NotStartedByThisProcess_SaysSo(
	t *testing.T,
) {
	assert.ErrorIs(t, awaitFirst(os.Getpid()), unix.ECHILD)
}
