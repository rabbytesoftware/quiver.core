//go:build darwin || linux

package group

import (
	"bufio"
	"context"
	"os/exec"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnyRuns_AForkingShell_CountsItsChild(
	t *testing.T,
) {
	ctx := context.Background()
	shell := exec.Command("sh", "-c", "sleep 300 & echo $!; wait")
	shell.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	output, err := shell.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, shell.Start())
	leader := int32(shell.Process.Pid)
	t.Cleanup(func() { _ = syscall.Kill(-int(leader), syscall.SIGKILL) })
	said := bufio.NewScanner(output)
	require.True(t, said.Scan())
	child, err := strconv.ParseInt(said.Text(), 10, 32)
	require.NoError(t, err)

	members, err := MembersOf(ctx, leader)
	require.NoError(t, err)
	assert.ElementsMatch(t, []int32{leader, int32(child)}, members)
	assert.True(t, AnyRuns(ctx, leader, members))

	require.NoError(t, shell.Process.Kill())
	require.Error(t, shell.Wait())
	assert.True(t, AnyRuns(ctx, leader, []int32{int32(child)}))
}
