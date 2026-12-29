//go:build darwin || linux

package program

import (
	"context"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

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
