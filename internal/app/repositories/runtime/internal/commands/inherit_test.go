package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestInherit_TakesTheRuntimeAsItIs(
	t *testing.T,
) {
	rt := domainRuntime.ArrowRuntime{
		Ref: "github.com/user/app@nightly", State: domain.ArrowStateOutdated,
		LastReturn: &domainRuntime.Return{Method: domain.MethodExecute},
	}
	command := commands.Inherit{Runtime: rt}

	require.NoError(t, command.Validate(nil))
	require.NoError(t, command.Validate(&domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}))

	assert.Equal(t, "github.com/user/app@nightly", command.AggregateID())
	assert.Equal(t, "runtime.recovered.github.com/user/app@nightly", command.EventName())
	assert.True(t, command.ShouldSnapshot())
	assert.Equal(t, rt, command.EmitEvent(nil))
}

func TestInherit_WhileSomethingRuns_IsRefused(
	t *testing.T,
) {
	running := domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{}}

	assert.ErrorIs(t, commands.Inherit{}.Validate(&running), asynxModels.ErrValidation)
	assert.ErrorIs(t, commands.Inherit{Runtime: running}.Validate(nil), asynxModels.ErrValidation)
}
