//go:build windows

package process

import (
	"os/exec"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestResumeAll_ASuspendedProgram_RunsToItsEnd(
	t *testing.T,
) {
	cmd := exec.CommandContext(t.Context(), "cmd.exe", "/C", "exit 3")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}
	require.NoError(t, cmd.Start())
	assert.False(t, hasEnded(cmd.Process.Pid))

	require.NoError(t, resumeAll(cmd.Process.Pid))

	assert.Error(t, cmd.Wait())
	assert.Equal(t, 3, cmd.ProcessState.ExitCode())
}

func TestResumeAll_NobodyHasTheNumber_SaysSo(
	t *testing.T,
) {
	assert.ErrorIs(t, resumeAll(1), windows.ERROR_NOT_FOUND)
}
