package commands

import (
	"strconv"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

type DeallocatePort struct {
	Port int
}

func (c DeallocatePort) AggregateID() string {
	return strconv.Itoa(c.Port)
}

func (c DeallocatePort) EventName() string {
	return ports.EventDeallocated
}

func (c DeallocatePort) ShouldSnapshot() bool {
	return true
}

func (c DeallocatePort) Validate(
	current *ports.PortAllocation,
) error {
	if current == nil {
		return asynxModels.ErrValidation
	}
	return nil
}

func (c DeallocatePort) EmitEvent(
	_ *ports.PortAllocation,
) ports.PortAllocation {
	return ports.PortAllocation{}
}
