//go:build darwin || linux

package liveness

import (
	"io"
	"math"
	"os"
	"os/exec"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsAlive_FollowsAProgramToItsEnd(
	t *testing.T,
) {
	program := exec.Command("cat")
	input, err := program.StdinPipe()
	require.NoError(t, err)
	output, err := program.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, program.Start())
	assert.True(t, IsAlive(t, program.Process.Pid))

	require.NoError(t, input.Close())
	_, err = io.Copy(io.Discard, output)
	require.NoError(t, err)
	require.NoError(t, program.Wait())

	assert.False(t, IsAlive(t, program.Process.Pid))
}

func TestLook_ANumberNoProgramHas_IsAnError(
	t *testing.T,
) {
	for _, pid := range []int{-1, 0, math.MaxInt32 + 1} {
		_, err := look(pid)
		assert.Error(t, err)
	}
}

func TestLook_WhileTheSystemCannotBeRead_IsAnError(
	t *testing.T,
) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux reads programs from a folder")
	}
	t.Setenv("HOST_PROC", t.TempDir())

	_, err := look(os.Getpid())

	assert.Error(t, err)
}
