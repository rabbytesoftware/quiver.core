//go:build darwin || linux

package process

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

const strangersStart = "1/1"

func TestTrackedProgram_Signal_AStrangerInItsPlace_IsLeftAlone(
	t *testing.T,
) {
	ctx := context.Background()
	stranger := startTestProcess(t, "sleep 300")
	t.Cleanup(func() { _ = stranger.Kill(ctx) })
	program := &trackedProgram{pid: stranger.PID(), starts: map[int]string{stranger.PID(): strangersStart}}

	err := program.Signal(ctx, domainstep.SignalKindKill)

	require.ErrorIs(t, err, models.ErrProgramGone)
	assert.True(t, anyRuns(ctx, stranger.PID(), []int{stranger.PID()}))
}

func TestTrackedProgram_Signal_OnlyAChildIsStillKnown_ReachesTheGroup(
	t *testing.T,
) {
	ctx := context.Background()
	proc, leader, child := startForkingShellProcess(t, ctx, 5*time.Second)
	starts, err := startsOf(ctx, []int{child})
	require.NoError(t, err)
	program := &trackedProgram{pid: leader, starts: starts}

	require.NoError(t, program.Signal(ctx, domainstep.SignalKindKill))

	<-proc.Done()
}

func TestTrackedProgram_AwaitEnd_SaysWhetherTheEndWasSeen(
	t *testing.T,
) {
	proc := startTestProcess(t, "sleep 300")
	program, err := Take(context.Background(), proc.PID(), proc.StartedAt())
	require.NoError(t, err)
	unfollowed, unfollow := context.WithCancel(context.Background())
	unfollow()

	assert.False(t, program.HasEnded(context.Background()))
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, program.AwaitEnd(unfollowed))

	require.NoError(t, proc.Kill(context.Background()))
	assert.True(t, program.HasEnded(context.Background()))
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, program.AwaitEnd(context.Background()))
}
