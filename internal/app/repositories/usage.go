package repositories

import (
	"context"
	"fmt"

	repoarrow "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
)

func (c *Container) wireUsage() error {
	c.usage = repoarrow.NewKeepUsage(c.Arrow)
	if err := c.Runtime.OnRuntimeEnded(c.usage.AfterRun); err != nil {
		return fmt.Errorf("repositories: wire usage: %w", err)
	}
	if err := c.Arrow.OnArrowAdded(c.usage.AfterAdding); err != nil {
		return fmt.Errorf("repositories: wire usage: %w", err)
	}
	if err := c.Arrow.OnArrowUpdated(c.usage.AfterAdvancing); err != nil {
		return fmt.Errorf("repositories: wire usage: %w", err)
	}
	return nil
}

func (c *Container) shutdownUsage(
	ctx context.Context,
) error {
	if c.usage == nil {
		return nil
	}
	return c.usage.Shutdown(ctx)
}
