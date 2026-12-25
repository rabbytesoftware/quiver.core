package shutdown

import (
	"context"
	"sync"
	"time"
)

type Group interface {
	Go(
		ctx context.Context,
		run func(
			ctx context.Context,
		),
	) bool
	Linger(
		ctx context.Context,
		run func(
			ctx context.Context,
		),
	) bool
	Wait(
		ctx context.Context,
	) error
	Stop(
		ctx context.Context,
	) error
}

type group struct {
	mu      sync.Mutex
	stopped bool
	end     sync.Once
	ending  chan struct{}
	half    time.Duration
	running sync.WaitGroup
}

func NewGroup() Group {
	return &group{ending: make(chan struct{})}
}

func (g *group) Go(
	ctx context.Context,
	run func(
		ctx context.Context,
	),
) bool {
	return g.start(ctx, run, g.cancelAtStop)
}

func (g *group) Linger(
	ctx context.Context,
	run func(
		ctx context.Context,
	),
) bool {
	return g.start(ctx, run, g.cancelHalfway)
}

func (g *group) start(
	ctx context.Context,
	run func(
		ctx context.Context,
	),
	watch func(
		run context.Context,
		cancel context.CancelCauseFunc,
	),
) bool {
	if !g.admit() {
		return false
	}

	runCtx, cancel := context.WithCancelCause(ctx)
	go watch(runCtx, cancel)
	go func() {
		defer g.running.Done()
		defer cancel(nil)
		run(runCtx)
	}()
	return true
}

func (g *group) Wait(
	ctx context.Context,
) error {
	g.refuse()
	return g.untilEnded(ctx)
}

func (g *group) Stop(
	ctx context.Context,
) error {
	g.refuse()
	g.end.Do(func() { g.finish(shareOf(ctx, 2)) })
	return g.untilEnded(ctx)
}

func (g *group) finish(
	half time.Duration,
) {
	g.half = half
	close(g.ending)
}

func (g *group) untilEnded(
	ctx context.Context,
) error {
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		g.running.Wait()
	}()

	select {
	case <-ended:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *group) cancelAtStop(
	run context.Context,
	cancel context.CancelCauseFunc,
) {
	select {
	case <-g.ending:
		cancel(ErrEnding)
	case <-run.Done():
	}
}

func (g *group) cancelHalfway(
	run context.Context,
	cancel context.CancelCauseFunc,
) {
	defer cancel(ErrEnding)
	select {
	case <-run.Done():
		return
	case <-g.ending:
	}
	if g.half == unbounded {
		<-run.Done()
		return
	}
	half, end := context.WithTimeout(run, g.half)
	defer end()
	<-half.Done()
}

func (g *group) admit() bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.stopped {
		return false
	}
	g.running.Add(1)
	return true
}

func (g *group) refuse() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopped = true
}
