package commands

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func TestClosePort(
	t *testing.T,
) {
	cmd := ClosePort{Port: 8080}

	assert.Equal(t, "8080", cmd.AggregateID())
	assert.Equal(t, ports.EventClosed, cmd.EventName())
	assert.True(t, cmd.ShouldSnapshot())
	assert.ErrorIs(t, cmd.Validate(nil), asynxModels.ErrValidation)
	assert.ErrorIs(t, cmd.Validate(&ports.PortAllocation{}), asynxModels.ErrValidation)
	assert.ErrorIs(t, cmd.Validate(gamePort()), asynxModels.ErrValidation)
	assert.NoError(t, cmd.Validate(openGamePort()))
	assert.Equal(t, *gamePort(), cmd.EmitEvent(openGamePort()))
}
