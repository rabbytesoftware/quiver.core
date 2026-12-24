package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

type crew struct {
	running shutdown.Group
	signal  chan struct{}
}

func newCrew() *crew {
	return &crew{running: shutdown.NewGroup(), signal: make(chan struct{}, 1)}
}

func (c *crew) wake() {
	select {
	case c.signal <- struct{}{}:
	default:
	}
}

func (c *crew) spawn(
	ctx context.Context,
	work func(),
) bool {
	return c.running.Go(ctx, func(context.Context) {
		defer c.wake()
		work()
	})
}
