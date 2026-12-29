//go:build darwin || linux

package program

import (
	"bufio"
	"context"
	"math"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

const strangersStart = "1/1"

func startGroup(
	t *testing.T,
) (leader int, child int32, ended <-chan struct{}) {
	t.Helper()
	shell := exec.Command("sh", "-c", "sleep 300 & echo $!; wait")
	shell.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	output, err := shell.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, shell.Start())
	leader = shell.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-leader, syscall.SIGKILL) })

	said := bufio.NewScanner(output)
	require.True(t, said.Scan())
	id, err := strconv.ParseInt(said.Text(), 10, 32)
	require.NoError(t, err)

	reaped := make(chan struct{})
	go func() {
		defer close(reaped)
		for said.Scan() {
		}
		_ = shell.Wait()
	}()
	return leader, int32(id), reaped
}

func startGroupOfOwnChildren(
	t *testing.T,
) (leader int, reapAll func()) {
	t.Helper()
	first := exec.Command("sleep", "300")
	first.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, first.Start())
	leader = first.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-leader, syscall.SIGKILL) })

	second := exec.Command("sleep", "300")
	second.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: leader}
	require.NoError(t, second.Start())

	return leader, func() {
		_ = first.Wait()
		_ = second.Wait()
	}
}

func startOf(
	t *testing.T,
	pid int,
) string {
	t.Helper()
	startedAt, err := StartedAt(context.Background(), pid)
	require.NoError(t, err)
	require.NotEmpty(t, startedAt)
	return startedAt
}

func killGroup(
	_ context.Context,
	pid int,
	_ domainstep.SignalKind,
) error {
	return syscall.Kill(-pid, syscall.SIGKILL)
}

func TestTake_OwnProgram_CanBeSignalled(
	t *testing.T,
) {
	ctx := context.Background()
	leader, reapAll := startGroupOfOwnChildren(t)

	program, err := Take(ctx, leader, startOf(t, leader), killGroup)
	require.NoError(t, err)
	require.NoError(t, program.Signal(ctx, domainstep.SignalKindKill))

	reapAll()
	require.ErrorIs(t, program.Signal(ctx, domainstep.SignalKindKill), models.ErrProgramGone)
}

func TestTake_NotOurProgram_IsRefused(
	t *testing.T,
) {
	leader, _, _ := startGroup(t)
	testCases := []struct {
		name      string
		pid       int
		startedAt string
	}{
		{name: "another start time", pid: leader, startedAt: strangersStart},
		{name: "no start time", pid: leader},
		{name: "no pid", startedAt: startOf(t, leader)},
		{name: "a pid the system can't give", pid: math.MaxInt32 + 1, startedAt: startOf(t, leader)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Take(context.Background(), tc.pid, tc.startedAt, killGroup)
			assert.ErrorIs(t, err, models.ErrProgramGone)
		})
	}
}

func TestTake_WithoutAnotherLimit_AStopHasThirtySeconds(
	t *testing.T,
) {
	leader, _, _ := startGroup(t)

	program, err := Take(context.Background(), leader, startOf(t, leader), killGroup)

	require.NoError(t, err)
	assert.Equal(t, 30*time.Second, program.(*trackedProgram).stopLimit)
}

func TestTrackedProgram_Signal_AStrangerInItsPlace_IsLeftAlone(
	t *testing.T,
) {
	ctx := context.Background()
	leader, _, _ := startGroup(t)
	program := &trackedProgram{
		leader: int32(leader),
		starts: map[int32]string{int32(leader): strangersStart},
		signal: killGroup,
	}

	err := program.Signal(ctx, domainstep.SignalKindKill)

	require.ErrorIs(t, err, models.ErrProgramGone)
	assert.NoError(t, syscall.Kill(leader, 0))
}

func TestTrackedProgram_Signal_OnlyAChildIsStillKnown_ReachesTheGroup(
	t *testing.T,
) {
	ctx := context.Background()
	leader, child, ended := startGroup(t)
	program := &trackedProgram{
		leader: int32(leader),
		starts: map[int32]string{child: startOf(t, int(child))},
		signal: killGroup,
	}

	require.NoError(t, program.Signal(ctx, domainstep.SignalKindKill))

	<-ended
}

func TestTrackedProgram_AwaitEnd_SaysWhetherTheEndWasSeen(
	t *testing.T,
) {
	ctx := context.Background()
	leader, _, ended := startGroup(t)
	program, err := Take(ctx, leader, startOf(t, leader), killGroup)
	require.NoError(t, err)
	unfollowed, unfollow := context.WithCancel(ctx)
	unfollow()

	assert.False(t, program.HasEnded(ctx))
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, program.AwaitEnd(unfollowed))

	require.NoError(t, killGroup(ctx, leader, domainstep.SignalKindKill))
	<-ended
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, program.AwaitEnd(ctx))
	assert.True(t, program.HasEnded(ctx))
}
