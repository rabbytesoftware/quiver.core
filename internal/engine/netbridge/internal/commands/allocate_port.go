package commands

import (
	"strconv"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
)

type AllocatePort struct {
	Port     int
	Protocol netbridge.Protocol
	OwnerKey string
	Name     string
}

func (c AllocatePort) AggregateID() string {
	return strconv.Itoa(c.Port)
}

func (c AllocatePort) EventName() string {
	return ports.EventAllocated
}

func (c AllocatePort) ShouldSnapshot() bool {
	return true
}

func (c AllocatePort) Validate(
	current *ports.PortAllocation,
) error {
	if isAllocated(current) {
		return asynxModels.ErrValidation
	}
	return nil
}

func (c AllocatePort) EmitEvent(
	_ *ports.PortAllocation,
) ports.PortAllocation {
	return ports.PortAllocation{
		Port:     c.Port,
		Protocol: c.Protocol,
		OwnerKey: c.OwnerKey,
		Name:     c.Name,
	}
}

func isAllocated(
	current *ports.PortAllocation,
) bool {
	return current != nil && current.Port != 0
}
