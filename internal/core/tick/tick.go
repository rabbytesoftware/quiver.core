package tick

import (
	"context"
	"time"
)

func Pause(
	ctx context.Context,
	length time.Duration,
) bool {
	timer := time.NewTimer(length)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}
