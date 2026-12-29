package liveness

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestIsAlive_AnUncollectedProgram_IsDead(
	t *testing.T,
) {
	program := exec.Command("true")
	require.NoError(t, program.Start())
	t.Cleanup(func() { _ = program.Wait() })
	require.NoError(t, unix.Waitid(unix.P_PID, program.Process.Pid, nil, unix.WEXITED|unix.WNOWAIT, nil))

	assert.False(t, IsAlive(t, program.Process.Pid))
}
