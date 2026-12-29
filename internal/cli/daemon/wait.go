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
	late := ErrNotAnswering
	for {
		err := m.notReady(ctx)
		if err == nil {
			return nil
		}
		late = whyLate(late, err)
		isLate := time.Now().After(deadline)
		if isLate && m.IsLive() {
			return late
		}
		if isLate {
			return fmt.Errorf("daemon: %s", m.bootFailure())
		}
		if !tick.Pause(ctx, bootPoll) {
			return fmt.Errorf("daemon: waiting for socket: %w", ctx.Err())
		}
	}
}

func whyLate(
	before error,
	err error,
) error {
	if client.IsStarting(err) {
		return ErrStillStarting
	}
	return before
}

func (m *Manager) notReady(
	ctx context.Context,
) error {
	core, err := client.New(gateway.LocalURI(m.Socket))
	if err != nil {
		return err
	}
	asking, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	err = core.Health(asking)
	if _, isSilent := errors.AsType[*client.ConnError](err); isSilent || client.IsStarting(err) {
		return err
	}
	return asking.Err()
}
