package draining

import (
	"context"
	"sync"

	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type Draining struct {
	mu     sync.Mutex
	closed bool
	active sync.WaitGroup
}

func (d *Draining) Add(
	method string,
) (func(), bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, false
	}
	if !wizardPkg.IsOneShotMethod(method) {
		return func() {}, true
	}
	d.active.Add(1)
	return d.active.Done, true
}

func (d *Draining) Wait(
	ctx context.Context,
) error {
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()

	done := make(chan struct{})
	go func() {
		d.active.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
