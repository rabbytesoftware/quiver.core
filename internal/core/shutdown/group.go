package shutdown

import (
	"context"
	"sync"
)

type Group interface {
	Go(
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
	if !g.admit() {
		return false
	}

	runCtx, cancel := context.WithCancel(ctx)
	go g.cancelAtStop(runCtx, cancel)
	go func() {
		defer g.running.Done()
		defer cancel()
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
	g.end.Do(func() { close(g.ending) })
	return g.untilEnded(ctx)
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
	cancel context.CancelFunc,
) {
	select {
	case <-g.ending:
		cancel()
	case <-run.Done():
	}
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
