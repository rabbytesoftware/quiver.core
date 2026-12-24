package exposure

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const stopParts = 2

type Exposure interface {
	Follow(
		ns domain.Namespace,
	)
	Recover(
		known []domain.Namespace,
	)
	StopRenewal(
		ctx context.Context,
	) error
	Stop(
		ctx context.Context,
	) error
}

type exposure struct {
	ports          Ports
	current        CurrentFn
	settling       sync.Mutex
	mu             sync.Mutex
	stopped        bool
	renewalStopped bool
	following      sync.WaitGroup
	lifetime       context.Context
	interrupt      context.CancelFunc
}

func New(
	ports Ports,
	current CurrentFn,
) Exposure {
	lifetime, interrupt := context.WithCancel(context.Background())
	return &exposure{ports: ports, current: current, lifetime: lifetime, interrupt: interrupt}
}

func (e *exposure) Follow(
	ns domain.Namespace,
) {
	e.inBackground(func(ctx context.Context) { e.settle(ctx, ns) })
}

func (e *exposure) Recover(
	known []domain.Namespace,
) {
	e.inBackground(func(ctx context.Context) { e.recover(ctx, known) })
}

func (e *exposure) recover(
	ctx context.Context,
	known []domain.Namespace,
) {
	for _, ns := range known {
		e.settle(ctx, ns)
	}
	e.startRenewal(ctx)
}

func (e *exposure) inBackground(
	work func(ctx context.Context),
) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return
	}
	e.following.Go(func() { work(e.lifetime) })
}

func (e *exposure) startRenewal(
	ctx context.Context,
) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.renewalStopped || ctx.Err() != nil {
		return
	}
	e.ports.StartRenewal(ctx)
}

func (e *exposure) StopRenewal(
	ctx context.Context,
) error {
	e.refuseRenewal()
	return e.ports.StopRenewal(ctx)
}

func (e *exposure) refuseRenewal() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.renewalStopped = true
}

func (e *exposure) settle(
	ctx context.Context,
	ns domain.Namespace,
) {
	e.settling.Lock()
	defer e.settling.Unlock()
	if ctx.Err() != nil {
		return
	}
	rt, err := e.current(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "runtime: ports not settled, the arrow's state is unreadable", "ns", ns, "err", err)
		return
	}
	if rt == nil || rt.State == domain.ArrowStateDetached {
		return
	}
	err = e.ports.Expose(ctx, ns.String(), openedBy(*rt))
	if err != nil {
		slog.WarnContext(ctx, "runtime: ports not settled", "ns", ns, "err", err)
	}
}

func openedBy(
	rt domainRuntime.ArrowRuntime,
) []string {
	if rt.Execution == nil {
		return nil
	}
	return rt.Execution.Ports
}

func (e *exposure) Stop(
	ctx context.Context,
) error {
	e.refuse()
	closing, release := shutdown.Share(ctx, stopParts)
	defer release()
	err := shutdown.WaitFor(closing, e.following.Wait)
	e.interrupt()
	return errors.Join(err, shutdown.WaitFor(ctx, e.following.Wait))
}

func (e *exposure) refuse() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopped = true
}
