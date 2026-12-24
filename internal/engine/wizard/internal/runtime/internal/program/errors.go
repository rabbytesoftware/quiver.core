package program

import "errors"

var (
	ErrNotRunning    = errors.New("program: no process of it is running")
	ErrStillRunning  = errors.New("program: still running")
	ErrInvalidSignal = errors.New("program: unsupported signal kind")
)
