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
		{Name: "drain", Run: s.waitDrains},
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

func (s *runtimeRepository) tryAddDrain(
	endsWithCore bool,
) (func(), bool) {
	s.drainMu.Lock()
	defer s.drainMu.Unlock()
	if s.drainClosed {
		return nil, false
	}
	if !endsWithCore {
		return func() {}, true
	}
	s.drainWg.Add(1)
	return s.drainWg.Done, true
}
