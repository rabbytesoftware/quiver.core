package commands

import (
	"strconv"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

type ReassignPort struct {
	Port     int
	OwnerKey string
	Name     string
}

func (c ReassignPort) AggregateID() string {
	return strconv.Itoa(c.Port)
}

func (c ReassignPort) EventName() string {
	return ports.EventReassigned
}

func (c ReassignPort) ShouldSnapshot() bool {
	return true
}

func (c ReassignPort) Validate(
	current *ports.PortAllocation,
) error {
	if !isAllocated(current) {
		return asynxModels.ErrValidation
	}
	return nil
}

func (c ReassignPort) EmitEvent(
	current *ports.PortAllocation,
) ports.PortAllocation {
	reassigned := *current
	reassigned.OwnerKey = c.OwnerKey
	reassigned.Name = c.Name
	return reassigned
}
