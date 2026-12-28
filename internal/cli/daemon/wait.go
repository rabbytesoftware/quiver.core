package daemon

import (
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
	deadline := time.Now().Add(m.BootTimeout)
	for !m.isReady(ctx) {
		isLate := time.Now().After(deadline)
		if isLate && m.IsLive() {
			return ErrStillStarting
		}
		if isLate {
			return fmt.Errorf("daemon: %s", m.bootFailure())
		}
		if !tick.Pause(ctx, bootPoll) {
			return fmt.Errorf("daemon: waiting for socket: %w", ctx.Err())
		}
	}
	return nil
}

func (m *Manager) isReady(
	ctx context.Context,
) bool {
	core, err := client.New(gateway.LocalURI(m.Socket))
	if err != nil || !m.IsLive() {
		return false
	}
	asking, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	err = core.Health(asking)
	_, isSilent := errors.AsType[*client.ConnError](err)
	return !isSilent && !client.IsStarting(err) && asking.Err() == nil
}
