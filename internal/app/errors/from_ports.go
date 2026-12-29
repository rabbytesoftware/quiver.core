package errors

import (
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

func FromPorts(
	err error,
) error {
	if invalid, ok := errors.AsType[*netbridge.InvalidNumberError](err); ok {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, invalid)
	}
	if taken, ok := errors.AsType[*netbridge.PortTakenError](err); ok {
		return portTaken(taken)
	}
	return err
}

func portTaken(
	taken *netbridge.PortTakenError,
) error {
	if taken.NotClosedYet {
		return NewPortNotClosedYet(taken.Name, taken.Number)
	}
	return NewPortTaken(taken.Name, taken.Number)
}
