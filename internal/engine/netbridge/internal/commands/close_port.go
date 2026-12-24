package commands

import (
	"strconv"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

type ClosePort struct {
	Port int
}

func (c ClosePort) AggregateID() string {
	return strconv.Itoa(c.Port)
}

func (c ClosePort) EventName() string {
	return ports.EventClosed
}

func (c ClosePort) ShouldSnapshot() bool {
	return true
}

func (c ClosePort) Validate(
	current *ports.PortAllocation,
) error {
	if !isAllocated(current) || !current.Open {
		return asynxModels.ErrValidation
	}
	return nil
}

func (c ClosePort) EmitEvent(
	current *ports.PortAllocation,
) ports.PortAllocation {
	closed := *current
	closed.Open = false
	return closed
}
