package tick

import (
	"context"
	"time"
)

func Await(
	ctx context.Context,
	ticks <-chan time.Time,
) bool {
	select {
	case <-ctx.Done():
		return false
	case <-ticks:
		return ctx.Err() == nil
	}
}

func Pause(
	ctx context.Context,
	length time.Duration,
) bool {
	timer := time.NewTimer(length)
	defer timer.Stop()
	return Await(ctx, timer.C)
}
