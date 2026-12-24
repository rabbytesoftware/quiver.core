package archive

import (
	"errors"
	"fmt"
)

type LostError struct {
	run   string
	cause error
}

func (e *LostError) Error() string {
	return fmt.Sprintf("archive: the output of run %s was lost: %s", e.run, e.cause)
}

func (e *LostError) Unwrap() error {
	return ErrNoRun
}

func (e *LostError) Reason() error {
	reason := e.cause
	for next := errors.Unwrap(reason); next != nil; next = errors.Unwrap(reason) {
		reason = next
	}
	return reason
}
