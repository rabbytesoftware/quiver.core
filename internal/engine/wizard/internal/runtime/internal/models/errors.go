package models

import "errors"

var (
	ErrEmptyCommand   = errors.New("command cannot be empty")
	ErrInvalidState   = errors.New("invalid process state for operation")
	ErrNoProcess      = errors.New("no underlying OS process")
	ErrKillTimeout    = errors.New("timeout waiting for process to exit after kill")
	ErrInvalidTimeout = errors.New("timeout must be non-negative")
	ErrProgramGone    = errors.New("the program is no longer running")
	ErrStillRunning   = errors.New("the program is still running")
	ErrStartUnknown   = errors.New("the program's start time was never recorded")
	ErrInvalidSignal  = errors.New("unsupported signal kind")
)
