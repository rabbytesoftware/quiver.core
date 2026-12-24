package attachment

import (
	"context"
	"time"
)

func Attachment(
	ctx context.Context,
	running func() bool,
	ticks <-chan time.Time,
) bool {
	alive := running()
	for alive && awaitTick(ctx, ticks) {
		alive = running()
	}
	return !alive
}

func awaitTick(
	ctx context.Context,
	ticks <-chan time.Time,
) bool {
	select {
	case <-ctx.Done():
		return false
	case <-ticks:
		return true
	}
}
