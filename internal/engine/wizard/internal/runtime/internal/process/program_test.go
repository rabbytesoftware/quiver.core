//go:build darwin || linux

package process

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
)

func TestTake_OwnProgram_CanBeSignalled(
	t *testing.T,
) {
	ctx := context.Background()
	proc := startTestProcess(t, "sleep 300")

	program, err := Take(ctx, proc.PID(), proc.StartedAt())
	require.NoError(t, err)
	require.NoError(t, program.Signal(ctx, domainstep.SignalKindKill))

	<-proc.Done()
	require.ErrorIs(t, program.Signal(ctx, domainstep.SignalKindKill), models.ErrProgramGone)
}

func TestTake_NotOurProgram_IsRefused(
	t *testing.T,
) {
	proc := startTestProcess(t, "sleep 300")
	t.Cleanup(func() { _ = proc.Kill(context.Background()) })
	testCases := []struct {
		name      string
		pid       int
		startedAt string
		want      error
	}{
		{name: "another start time", pid: proc.PID(), startedAt: strangersStart, want: models.ErrProgramGone},
		{name: "a living pid without a start time", pid: proc.PID(), want: models.ErrStartUnknown},
		{name: "no pid", startedAt: proc.StartedAt(), want: models.ErrProgramGone},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Take(context.Background(), tc.pid, tc.startedAt)
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestTake_WithoutAnotherLimit_AStopHasThirtySeconds(
	t *testing.T,
) {
	proc := startTestProcess(t, "sleep 300")
	t.Cleanup(func() { _ = proc.Kill(context.Background()) })

	program, err := Take(context.Background(), proc.PID(), proc.StartedAt())

	require.NoError(t, err)
	assert.Equal(t, 30*time.Second, program.(*trackedProgram).stopLimit)
}
