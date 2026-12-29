package app

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

const stoppingParts = 4

func (c *Container) stopRenewal(
	ctx context.Context,
) error {
	if c.repos == nil {
		return nil
	}
	part, release := shutdown.Share(ctx, stoppingParts)
	defer release()
	return c.repos.Runtime.StopRenewal(part)
}
