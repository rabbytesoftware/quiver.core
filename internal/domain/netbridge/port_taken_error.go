package netbridge

import "fmt"

type PortTakenError struct {
	Name         string
	Number       int
	NotClosedYet bool
}

func (e *PortTakenError) Error() string {
	if e.NotClosedYet {
		return fmt.Sprintf("netbridge: the earlier opening of port %d isn't closed on the router yet, so %s can't have it", e.Number, e.Name)
	}
	return fmt.Sprintf("netbridge: port %d is already in use, so %s can't have it", e.Number, e.Name)
}
