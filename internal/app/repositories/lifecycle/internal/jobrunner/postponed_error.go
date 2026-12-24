package jobrunner

import "fmt"

type postponedError struct {
	cause error
}

func (e *postponedError) Error() string {
	return fmt.Sprintf("not done yet: %s", e.cause)
}

func (e *postponedError) Unwrap() error {
	return e.cause
}
