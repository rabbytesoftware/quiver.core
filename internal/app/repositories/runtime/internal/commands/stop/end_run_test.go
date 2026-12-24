package stop_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestEndRun_TheRunIsOverBeforeItsStop(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	running.Execution.Surface = &domainRuntime.Surface{Mode: domainRuntime.SurfaceModeListen}
	row := stoppingRow(running)
	cmd := stop.EndRun{Namespace: testNs(), ExecutionID: "main"}

	require.NoError(t, cmd.Validate(&row))
	got := cmd.EmitEvent(&row)

	assert.Equal(t, domain.ArrowStateStopping, got.State)
	assert.Equal(t, "stop", got.Execution.ID)
	assert.True(t, got.Execution.Stops.IsOver)
	assert.Nil(t, got.Execution.Stops.Surface)
	assert.Nil(t, got.Process)
	assert.False(t, row.Execution.Stops.IsOver)
	assert.Equal(t, "runtime.stopped."+testNs().String(), cmd.EventName())
	assert.Equal(t, testNs().String(), cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}

func TestEndRun_NothingStopsIt_IsSuperseded(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	stopping := stoppingRow(running)

	require.ErrorIs(t, stop.EndRun{ExecutionID: "main"}.Validate(&running), apperrors.ErrExecutionSuperseded)
	require.ErrorIs(t, stop.EndRun{ExecutionID: "stop"}.Validate(&stopping), apperrors.ErrExecutionSuperseded)
	assert.ErrorIs(t, stop.EndRun{ExecutionID: "gone"}.Validate(&stopping), apperrors.ErrExecutionSuperseded)
}

func TestEndRun_RemembersAProgramThatCouldNotBeEnded(
	t *testing.T,
) {
	before, now := started(1), started(2)
	row := stoppingRow(busyRow(domain.ArrowStateRunning, domain.MethodExecute))
	row.Unended = domainRuntime.Processes{before}
	cmd := stop.EndRun{Namespace: testNs(), ExecutionID: "main"}

	assert.Equal(t, domainRuntime.Processes{before}, cmd.EmitEvent(&row).Unended)
	cmd.Unended = domainRuntime.Processes{now}
	assert.Equal(t, domainRuntime.Processes{before, now}, cmd.EmitEvent(&row).Unended)
}
