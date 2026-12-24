package exposure

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	stopParts     = 2
	answerTimeout = 30 * time.Second
)

type Exposure interface {
	Follow(
		ctx context.Context,
		ns domain.Namespace,
	)
	Settle(
		ctx context.Context,
		ns domain.Namespace,
	) error
	StartRenewal(
		ctx context.Context,
	)
	StopRenewal(
		ctx context.Context,
	) error
	Stop(
		ctx context.Context,
	) error
}

type exposure struct {
	nb      Ports
	current CurrentFn
	turns   turn.Turn[domain.Namespace]
	early   shutdown.Group
	work    shutdown.Group
}

func New(
	nb Ports,
	current CurrentFn,
) Exposure {
	return &exposure{
		nb:      nb,
		current: current,
		turns:   turn.New[domain.Namespace](),
		early:   shutdown.NewGroup(),
		work:    shutdown.NewGroup(),
	}
}

func (e *exposure) Follow(
	ctx context.Context,
	ns domain.Namespace,
) {
	ctx = context.WithoutCancel(ctx)
	settle := func(ctx context.Context) { e.settle(ctx, ns) }
	if !e.early.Go(ctx, settle) {
		e.work.Go(ctx, settle)
	}
}

func (e *exposure) Settle(
	ctx context.Context,
	ns domain.Namespace,
) error {
	answered, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()
	e.settle(answered, ns)
	return ctx.Err()
}

func (e *exposure) StartRenewal(
	ctx context.Context,
) {
	e.work.Go(context.WithoutCancel(ctx), e.renewAfterTheEarly)
}

func (e *exposure) renewAfterTheEarly(
	ctx context.Context,
) {
	if e.early.Wait(ctx) != nil {
		return
	}
	e.nb.StartRenewal(context.WithoutCancel(ctx))
}

func (e *exposure) StopRenewal(
	ctx context.Context,
) error {
	return e.nb.StopRenewal(ctx)
}

func (e *exposure) settle(
	ctx context.Context,
	ns domain.Namespace,
) {
	done, err := e.turns.Take(ctx, ns)
	if err != nil {
		return
	}
	defer done()
	err = e.nb.Expose(ctx, ns.String(), e.openedNow(ctx, ns))
	if err != nil {
		slog.WarnContext(ctx, "runtime: ports not settled", "ns", ns, "err", err)
	}
}

func (e *exposure) openedNow(
	ctx context.Context,
	ns domain.Namespace,
) []string {
	rt, err := e.current(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "runtime: the arrow's state is unreadable, so its ports are closed", "ns", ns, "err", err)
		return nil
	}
	if rt == nil {
		return nil
	}
	return openedBy(*rt)
}

func openedBy(
	rt domainRuntime.ArrowRuntime,
) (names []string) {
	for _, run := range rt.Runs() {
		names = append(names, run.Ports...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (e *exposure) Stop(
	ctx context.Context,
) error {
	closing, release := shutdown.Share(ctx, stopParts)
	defer release()
	err := errors.Join(e.early.Wait(closing), e.work.Wait(closing))
	return errors.Join(err, e.early.Stop(ctx), e.work.Stop(ctx))
}
