package netbridge

import "fmt"

type PortTakenError struct {
	Name   string
	Number int
}

func (e *PortTakenError) Error() string {
	return fmt.Sprintf("netbridge: port %d is already in use, so %s can't have it", e.Number, e.Name)
}
