package commands

import (
	"strconv"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

type OpenPort struct {
	Port int
}

func (c OpenPort) AggregateID() string {
	return strconv.Itoa(c.Port)
}

func (c OpenPort) EventName() string {
	return ports.EventOpened
}

func (c OpenPort) ShouldSnapshot() bool {
	return true
}

func (c OpenPort) Validate(
	current *ports.PortAllocation,
) error {
	if !isAllocated(current) || current.Open {
		return asynxModels.ErrValidation
	}
	return nil
}

func (c OpenPort) EmitEvent(
	current *ports.PortAllocation,
) ports.PortAllocation {
	opened := *current
	opened.Open = true
	return opened
}
