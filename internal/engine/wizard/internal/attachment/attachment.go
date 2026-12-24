package attachment

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

func Attachment(
	ctx context.Context,
	running func() bool,
	ticks <-chan time.Time,
) bool {
	alive := running()
	for alive && tick.Await(ctx, ticks) {
		alive = running()
	}
	return !alive
}
