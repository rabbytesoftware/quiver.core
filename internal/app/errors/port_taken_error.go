package errors

import "fmt"

type PortTakenError struct {
	name         string
	number       int
	notClosedYet bool
}

func NewPortTaken(
	name string,
	number int,
) *PortTakenError {
	return &PortTakenError{name: name, number: number}
}

func NewPortNotClosedYet(
	name string,
	number int,
) *PortTakenError {
	return &PortTakenError{name: name, number: number, notClosedYet: true}
}

func (e *PortTakenError) Error() string {
	if e.notClosedYet {
		return fmt.Sprintf("this arrow's earlier opening of port %d isn't closed on the router yet", e.number)
	}
	return fmt.Sprintf("port %d is already in use", e.number)
}

func (e *PortTakenError) Unwrap() error {
	return ErrPortTaken
}

func (e *PortTakenError) Detail() map[string]any {
	return map[string]any{"name": e.name, "port": e.number}
}
