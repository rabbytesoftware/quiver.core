package shutdown

import (
	"context"
	"sync"
)

type Group interface {
	Go(
		ctx context.Context,
		run func(ctx context.Context),
	) bool
	Stop(
		ctx context.Context,
	) error
}

type group struct {
	mu      sync.Mutex
	stopped bool
	ending  context.Context
	end     context.CancelFunc
	running sync.WaitGroup
}

func NewGroup() Group {
	ending, end := context.WithCancel(context.Background())
	return &group{ending: ending, end: end}
}

func (g *group) Go(
	ctx context.Context,
	run func(ctx context.Context),
) bool {
	if !g.admit() {
		return false
	}
	runCtx, cancel := context.WithCancel(ctx)
	forget := context.AfterFunc(g.ending, cancel)
	go func() {
		defer g.running.Done()
		defer cancel()
		defer forget()
		run(runCtx)
	}()
	return true
}

func (g *group) Stop(
	ctx context.Context,
) error {
	g.refuse()
	g.end()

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
