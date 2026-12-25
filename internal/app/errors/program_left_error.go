package errors

import (
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ProgramLeftError struct {
	Namespace domain.Namespace
	PID       int
}

func NewProgramLeft(
	ns domain.Namespace,
	pid int,
) error {
	return &ProgramLeftError{Namespace: ns, PID: pid}
}

func (e *ProgramLeftError) Error() string {
	return fmt.Sprintf("a program that the last run of %s left still runs and can't be ended: process %d", e.Namespace, e.PID)
}

func (e *ProgramLeftError) Is(
	target error,
) bool {
	return target == ErrProgramLeft
}

func (e *ProgramLeftError) Detail() map[string]any {
	return map[string]any{"namespace": e.Namespace.String(), "pid": e.PID}
}
