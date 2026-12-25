package program

import (
	"context"
	"errors"
)

var (
	ErrNotRunning    = errors.New("program: no process of it is running")
	ErrStillRunning  = errors.New("program: still running")
	ErrInvalidSignal = errors.New("program: unsupported signal kind")
)

func errOutOfTime(
	ctx context.Context,
) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrStillRunning
	}
	return ctx.Err()
}
