package errors

import "fmt"

type PortTakenError struct {
	name   string
	number int
}

func NewPortTaken(
	name string,
	number int,
) *PortTakenError {
	return &PortTakenError{name: name, number: number}
}

func (e *PortTakenError) Error() string {
	return fmt.Sprintf("port %d is already in use", e.number)
}

func (e *PortTakenError) Unwrap() error {
	return ErrPortTaken
}

func (e *PortTakenError) Detail() map[string]any {
	return map[string]any{"name": e.name, "port": e.number}
}
