package renewal

import (
	"context"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

type Renewal interface {
	Start(
		ctx context.Context,
	)
	Stop(
		ctx context.Context,
	) error
}

type renewal struct {
	renew    func(ctx context.Context)
	ticker   func() (ticks <-chan time.Time, stop func())
	starting sync.Once
	rounds   shutdown.Group
}

func New(
	renew func(ctx context.Context),
	ticker func() (ticks <-chan time.Time, stop func()),
) Renewal {
	return &renewal{renew: renew, ticker: ticker, rounds: shutdown.NewGroup()}
}

func (r *renewal) Start(
	ctx context.Context,
) {
	r.starting.Do(func() { r.rounds.Go(ctx, r.run) })
}

func (r *renewal) Stop(
	ctx context.Context,
) error {
	return r.rounds.Stop(ctx)
}

func (r *renewal) run(
	ctx context.Context,
) {
	ticks, stop := r.ticker()
	defer stop()
	r.renew(ctx)
	for ticked(ctx, ticks) {
		r.renew(ctx)
	}
}

func ticked(
	ctx context.Context,
	ticks <-chan time.Time,
) bool {
	select {
	case <-ctx.Done():
		return false
	case <-ticks:
		return true
	}
}
