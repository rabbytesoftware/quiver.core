package commands

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

func TestReassignPort(
	t *testing.T,
) {
	cmd := ReassignPort{Port: 8080, OwnerKey: "owner-2", Name: "SERVER_PORT"}
	want := *openGamePort()
	want.OwnerKey = "owner-2"
	want.Name = "SERVER_PORT"

	assert.Equal(t, "8080", cmd.AggregateID())
	assert.Equal(t, ports.EventReassigned, cmd.EventName())
	assert.True(t, cmd.ShouldSnapshot())
	assert.ErrorIs(t, cmd.Validate(nil), asynxModels.ErrValidation)
	assert.ErrorIs(t, cmd.Validate(&ports.PortAllocation{}), asynxModels.ErrValidation)
	assert.NoError(t, cmd.Validate(gamePort()))
	assert.Equal(t, want, cmd.EmitEvent(openGamePort()))
}
