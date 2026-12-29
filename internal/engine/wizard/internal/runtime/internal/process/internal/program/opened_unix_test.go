//go:build darwin || linux

package program

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func TestTake_AProgramInAGroupOfOthers_IsAddressedAlone(
	t *testing.T,
) {
	ctx := context.Background()
	leader, _ := startGroupOfOwnChildren(t)
	member := exec.Command("sleep", "300")
	member.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: leader}
	require.NoError(t, member.Start())
	pid := member.Process.Pid

	program, err := Take(ctx, pid, startOf(t, pid), func(
		_ context.Context,
		pid int,
		_ domainstep.SignalKind,
	) error {
		return syscall.Kill(AddressOf(pid), syscall.SIGTERM)
	})
	require.NoError(t, err)
	require.False(t, program.HasEnded(ctx))
	require.NoError(t, program.Signal(ctx, domainstep.SignalKindGraceful))
	require.Error(t, member.Wait())

	require.NoError(t, program.AwaitStop(ctx))
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, program.AwaitEnd(ctx))
	require.ErrorIs(t, program.Signal(ctx, domainstep.SignalKindGraceful), models.ErrProgramGone)
	assert.NoError(t, syscall.Kill(leader, 0), "the group it was in goes on")
}

func TestOpenedFrom_IsWhatTakeRecognises(
	t *testing.T,
) {
	ctx := context.Background()
	own, err := os.Executable()
	require.NoError(t, err)

	opened, err := OpenedFrom(ctx, []string{own})
	require.NoError(t, err)

	assert.Equal(t, os.Getpid(), opened[own].PID)
	_, err = Take(ctx, opened[own].PID, opened[own].StartedAt, killGroup)
	assert.NoError(t, err)
}
