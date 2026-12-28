package daemon

import (
	"context"
	"fmt"
	"time"
)

// waitLive polls the socket until it answers, ctx is cancelled, or
// BootTimeout elapses.
func (m *Manager) waitLive(ctx context.Context) error {
	deadline := time.Now().Add(m.BootTimeout)
	for {
		if m.IsLive() {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("daemon: %s", m.bootFailure())
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("daemon: waiting for socket: %w", ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
