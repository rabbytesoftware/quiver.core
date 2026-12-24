package router

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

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
}

type router struct {
	discover  func(ctx context.Context) []strategies.Strategy
	lease     time.Duration
	now       func() time.Time
	asking    sync.Mutex
	found     []strategies.Strategy
	mu        sync.Mutex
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
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	asked := r.wallClock()
	refused := ErrRefused
	opened := slices.ContainsFunc(r.known(ctx), func(s strategies.Strategy) bool {
		err := s.Forward(ctx, port, protocol, r.lease)
		refused = errors.Join(refused, err)
		return err == nil
	})
	if !opened {
		return refused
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
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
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
	r.asking.Lock()
	defer r.asking.Unlock()
	if len(r.found) == 0 {
		r.found = r.discover(ctx)
	}
	return r.found
}

func (r *router) wallClock() time.Time {
	return r.now().Round(0)
}
