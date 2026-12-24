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
		ctx context.Context,
		ns domain.Namespace,
	)
	Recover(
		ctx context.Context,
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
	ports    Ports
	current  CurrentFn
	settling sync.Mutex
	work     shutdown.Group
}

func New(
	ports Ports,
	current CurrentFn,
) Exposure {
	return &exposure{ports: ports, current: current, work: shutdown.NewGroup()}
}

func (e *exposure) Follow(
	ctx context.Context,
	ns domain.Namespace,
) {
	e.work.Go(context.WithoutCancel(ctx), func(ctx context.Context) { e.settle(ctx, ns) })
}

func (e *exposure) Recover(
	ctx context.Context,
	known []domain.Namespace,
) {
	e.work.Go(context.WithoutCancel(ctx), func(ctx context.Context) { e.recover(ctx, known) })
}

func (e *exposure) recover(
	ctx context.Context,
	known []domain.Namespace,
) {
	for _, ns := range known {
		e.settle(ctx, ns)
	}
	if ctx.Err() != nil {
		return
	}
	e.ports.StartRenewal(context.WithoutCancel(ctx))
}

func (e *exposure) StopRenewal(
	ctx context.Context,
) error {
	return e.ports.StopRenewal(ctx)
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
	closing, release := shutdown.Share(ctx, stopParts)
	defer release()
	err := e.work.Wait(closing)
	return errors.Join(err, e.work.Stop(ctx))
}
