package renewal

import (
	"context"
	"sync"
	"time"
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
	renew  func(ctx context.Context)
	ticker func() (ticks <-chan time.Time, stop func())
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func New(
	renew func(ctx context.Context),
	ticker func() (ticks <-chan time.Time, stop func()),
) Renewal {
	return &renewal{renew: renew, ticker: ticker}
}

func (r *renewal) Start(
	ctx context.Context,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		return
	}
	ctx, r.cancel = context.WithCancel(ctx)
	r.done = make(chan struct{})
	go r.run(ctx, r.done)
}

func (r *renewal) Stop(
	ctx context.Context,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel == nil {
		return nil
	}
	r.cancel()
	select {
	case <-r.done:
		r.cancel = nil
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *renewal) run(
	ctx context.Context,
	done chan<- struct{},
) {
	defer close(done)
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
