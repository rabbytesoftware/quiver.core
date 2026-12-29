package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestTakeBack_CoreEndedDuringTheStop_IsRunningAgain(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	running.Process.Group, running.Execution.Group = 4821, 4821
	row := stoppingRow(running)
	cmd := runtimecmds.TakeBack{Namespace: testNs()}

	require.NoError(t, cmd.Validate(&row))

	assert.Equal(t, running, cmd.EmitEvent(&row))
	assert.Equal(t, "runtime.recovered."+testNs().String(), cmd.EventName())
	assert.Equal(t, testNs().String(), cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}

func TestTakeBack_NothingWasBeingStopped_IsRefused(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	gone := stoppingRow(running)
	gone.Process = nil

	for _, row := range []*domainRuntime.ArrowRuntime{nil, &running, &gone} {
		assert.ErrorIs(t, runtimecmds.TakeBack{}.Validate(row), asynxModels.ErrValidation)
	}
}
