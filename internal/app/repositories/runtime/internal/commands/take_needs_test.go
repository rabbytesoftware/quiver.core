package commands

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestTakeNeeds_OnlyWhatWasStillToBeTaken(
	t *testing.T,
) {
	cmd := TakeNeeds{Namespace: "a/app@v1"}
	gone := domainRuntime.ArrowRuntime{Ref: "a/app@v1", State: domain.ArrowStateAbsent}
	left := gone
	left.NeedsLeft = true

	require.ErrorIs(t, cmd.Validate(nil), asynxModels.ErrValidation)
	require.ErrorIs(t, cmd.Validate(&gone), asynxModels.ErrValidation)
	require.NoError(t, cmd.Validate(&left))
	assert.Equal(t, gone, cmd.EmitEvent(&left))
	assert.Equal(t, "runtime.needs_taken.a/app@v1", cmd.EventName())
	assert.Equal(t, "a/app@v1", cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}
