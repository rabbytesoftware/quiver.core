package commands

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func gamePort() *ports.PortAllocation {
	return &ports.PortAllocation{Port: 8080, Protocol: netbridge.ProtocolUDP, OwnerKey: "owner-1", Name: "GAME_PORT"}
}

func openGamePort() *ports.PortAllocation {
	open := gamePort()
	open.Open = true
	return open
}

func TestOpenPort(
	t *testing.T,
) {
	cmd := OpenPort{Port: 8080}

	assert.Equal(t, "8080", cmd.AggregateID())
	assert.Equal(t, ports.EventOpened, cmd.EventName())
	assert.True(t, cmd.ShouldSnapshot())
	assert.ErrorIs(t, cmd.Validate(nil), asynxModels.ErrValidation)
	assert.ErrorIs(t, cmd.Validate(&ports.PortAllocation{}), asynxModels.ErrValidation)
	assert.ErrorIs(t, cmd.Validate(openGamePort()), asynxModels.ErrValidation)
	assert.NoError(t, cmd.Validate(gamePort()))
	assert.Equal(t, *openGamePort(), cmd.EmitEvent(gamePort()))
}
