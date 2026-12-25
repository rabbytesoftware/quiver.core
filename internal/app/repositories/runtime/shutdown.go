package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

func (s *runtimeRepository) Shutdown(
	ctx context.Context,
) error {
	return shutdown.Split(ctx, "runtime shutdown", []shutdown.Phase{
		{Name: "wizard", Run: s.shutdownWizard},
		{Name: "drain", Run: s.drains.Stop},
		{Name: "ports", Run: s.exposure.Stop},
		{Name: "aggregate", Run: s.axRuntime.Shutdown},
	})
}

func (s *runtimeRepository) shutdownWizard(
	ctx context.Context,
) error {
	if s.wizard == nil {
		return nil
	}
	return s.wizard.Shutdown(ctx)
}
