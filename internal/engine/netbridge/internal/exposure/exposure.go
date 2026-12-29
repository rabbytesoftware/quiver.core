package exposure

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
)

const (
	stopParts     = 2
	answerTimeout = 30 * time.Second
)

type Exposure interface {
	Expose(
		ctx context.Context,
		owner string,
		names []string,
	)
	Settle(
		ctx context.Context,
		owner string,
		names []string,
	) error
	Forget(
		owner string,
	)
	Stop(
		ctx context.Context,
	) error
}

type exposure struct {
	open   OpenFn
	mu     sync.Mutex
	wanted map[string][]string
	turns  turn.Turn[string]
	work   shutdown.Group
}

func New(
	open OpenFn,
) Exposure {
	return &exposure{
		open:   open,
		wanted: make(map[string][]string),
		turns:  turn.New[string](),
		work:   shutdown.NewGroup(),
	}
}

func (e *exposure) Expose(
	ctx context.Context,
	owner string,
	names []string,
) {
	if e.want(owner, names) {
		e.work.Go(context.WithoutCancel(ctx), func(ctx context.Context) { e.settle(ctx, owner) })
	}
}

func (e *exposure) Settle(
	ctx context.Context,
	owner string,
	names []string,
) error {
	e.want(owner, names)
	answered, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()
	e.settle(answered, owner)
	return ctx.Err()
}

func (e *exposure) Forget(
	owner string,
) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.wanted, owner)
}

func (e *exposure) want(
	owner string,
	names []string,
) (isNew bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	before, isKnown := e.wanted[owner]
	e.wanted[owner] = names
	return !isKnown || !slices.Equal(before, names)
}

func (e *exposure) wantedBy(
	owner string,
) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.wanted[owner]
}

func (e *exposure) settle(
	ctx context.Context,
	owner string,
) {
	done, err := e.turns.Take(ctx, owner)
	if err != nil {
		slog.WarnContext(ctx, "netbridge: ports not settled", "owner", owner, "err", err)
		return
	}
	defer done()
	err = e.open(ctx, owner, e.wantedBy(owner))
	if err != nil {
		slog.WarnContext(ctx, "netbridge: ports not settled", "owner", owner, "err", err)
	}
}

func (e *exposure) Stop(
	ctx context.Context,
) error {
	closing, release := shutdown.Share(ctx, stopParts)
	defer release()
	return errors.Join(e.work.Wait(closing), e.work.Stop(ctx))
}
