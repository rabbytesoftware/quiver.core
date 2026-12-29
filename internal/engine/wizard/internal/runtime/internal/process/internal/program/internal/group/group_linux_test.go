package group

import (
	"context"
	"os/exec"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestAnyRuns_AnUnreapedChild_HasEnded(
	t *testing.T,
) {
	cmd := exec.Command("true")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Wait() })
	pid := int32(cmd.Process.Pid)
	require.NoError(t, unix.Waitid(unix.P_PID, int(pid), nil, unix.WEXITED|unix.WNOWAIT, nil))

	assert.NoError(t, syscall.Kill(-int(pid), 0))
	assert.False(t, AnyRuns(context.Background(), pid, []int32{pid}))
}
