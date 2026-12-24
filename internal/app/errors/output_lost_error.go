package errors

import "fmt"

type OutputLostError struct {
	reason error
}

func NewOutputLost(
	reason error,
) *OutputLostError {
	return &OutputLostError{reason: reason}
}

func (e *OutputLostError) Error() string {
	return fmt.Sprintf("the output of the last run could not be kept: %s", e.reason)
}

func (e *OutputLostError) Unwrap() error {
	return ErrOutputNotFound
}
