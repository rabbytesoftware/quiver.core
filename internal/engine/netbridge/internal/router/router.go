package router

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

var ErrRefused = errors.New("netbridge: no router did what was asked")

const exchangeTimeout = 20 * time.Second

type Router interface {
	Open(
		ctx context.Context,
		port int,
		protocol netbridge.Protocol,
	) error
	Close(
		ctx context.Context,
		port int,
		protocol netbridge.Protocol,
	) error
	IsOpen(
		port int,
	) bool
	Stop(
		ctx context.Context,
	) error
}

type router struct {
	discover  func(ctx context.Context) []strategies.Strategy
	lease     time.Duration
	now       func() time.Time
	turn      sync.Mutex
	found     []strategies.Strategy
	asking    sync.WaitGroup
	mu        sync.Mutex
	stopped   bool
	openUntil map[int]time.Time
}

func New(
	discover func(ctx context.Context) []strategies.Strategy,
	lease time.Duration,
	now func() time.Time,
) Router {
	return &router{
		discover:  discover,
		lease:     lease,
		now:       now,
		openUntil: make(map[int]time.Time),
	}
}

func (r *router) Open(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	asked := r.wallClock()
	err := r.ask(ctx, func(ctx context.Context) error { return r.forward(ctx, port, protocol) })
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.openUntil[port] = asked.Add(r.lease)
	return nil
}

func (r *router) Close(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	r.forget(port)
	return r.ask(ctx, func(ctx context.Context) error { return r.reverse(ctx, port, protocol) })
}

func (r *router) ask(
	ctx context.Context,
	exchange func(ctx context.Context) error,
) error {
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	answer := make(chan error, 1)
	if !r.begin(func() { answer <- r.inTurn(ctx, exchange) }) {
		return ErrRefused
	}
	select {
	case err := <-answer:
		return err
	case <-ctx.Done():
		return errors.Join(ErrRefused, ctx.Err())
	}
}

func (r *router) begin(
	exchange func(),
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return false
	}
	r.asking.Go(exchange)
	return true
}

func (r *router) inTurn(
	ctx context.Context,
	exchange func(ctx context.Context) error,
) error {
	r.turn.Lock()
	defer r.turn.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return exchange(ctx)
}

func (r *router) forward(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	refused := ErrRefused
	opened := slices.ContainsFunc(r.known(ctx), func(s strategies.Strategy) bool {
		err := s.Forward(ctx, port, protocol, r.lease)
		refused = errors.Join(refused, err)
		return err == nil
	})
	if !opened {
		return refused
	}
	return nil
}

func (r *router) reverse(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	refused := ErrRefused
	closed := false
	for _, s := range r.known(ctx) {
		err := s.Reverse(ctx, port, protocol)
		refused = errors.Join(refused, err)
		closed = closed || err == nil
	}
	if !closed {
		return refused
	}
	return nil
}

func (r *router) IsOpen(
	port int,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wallClock().Before(r.openUntil[port])
}

func (r *router) Stop(
	ctx context.Context,
) error {
	r.refuse()
	return shutdown.WaitFor(ctx, r.asking.Wait)
}

func (r *router) refuse() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
}

func (r *router) forget(
	port int,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.openUntil, port)
}

func (r *router) known(
	ctx context.Context,
) []strategies.Strategy {
	if len(r.found) > 0 {
		return r.found
	}
	found := r.discover(ctx)
	if ctx.Err() == nil {
		r.found = found
	}
	return found
}

func (r *router) wallClock() time.Time {
	return r.now().Round(0)
}
