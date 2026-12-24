package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

const bootPoll = 100 * time.Millisecond

func (m *Manager) waitLive(
	ctx context.Context,
) error {
	var reason error
	deadline := time.Now().Add(m.BootTimeout)
	for {
		starting := m.whyStarting(ctx)
		if starting == nil && ctx.Err() == nil && m.IsLive() {
			return nil
		}
		if starting != nil {
			reason = starting
			deadline = time.Now().Add(m.BootTimeout)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("daemon: %s", m.bootFailure())
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("daemon: waiting for socket: %w", errors.Join(ctx.Err(), reason))
		case <-time.After(bootPoll):
		}
	}
}

func (m *Manager) whyStarting(
	ctx context.Context,
) error {
	core, err := client.New(gateway.LocalURI(m.Socket))
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if err := core.Health(ctx); client.IsStarting(err) {
		return err
	}
	return nil
}
