package daemon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/cli/client"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

const bootPoll = 100 * time.Millisecond

func (m *Manager) waitLive(
	ctx context.Context,
) error {
	var reason error
	deadline := time.Now().Add(m.BootTimeout)
	still := &stillStarting{say: m.Say, from: time.Now().Add(m.Quiet)}
	for {
		starting := m.whyStarting(ctx)
		if starting == nil && ctx.Err() == nil && m.IsLive() {
			return nil
		}
		reason, deadline = cmp.Or(starting, reason), m.extended(deadline, starting)
		still.hear(starting)
		if time.Now().After(deadline) {
			return fmt.Errorf("daemon: %s", m.bootFailure())
		}
		if !tick.Pause(ctx, bootPoll) {
			return fmt.Errorf("daemon: waiting for socket: %w", errors.Join(ctx.Err(), reason))
		}
	}
}

func (m *Manager) extended(
	deadline time.Time,
	starting error,
) time.Time {
	if starting == nil {
		return deadline
	}
	return time.Now().Add(m.BootTimeout)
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
