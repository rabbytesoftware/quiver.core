package router

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

const (
	exchangeTimeout = 20 * time.Second
	wholeNetwork    = "network"
)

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
	Clear(
		port int,
	)
	IsOpen(
		port int,
	) bool
	MayBeOpen(
		port int,
	) bool
	IsDue(
		port int,
	) bool
}

type router struct {
	discover  func(ctx context.Context) []strategies.Strategy
	asked     time.Duration
	now       func() time.Time
	searching turn.Turn[string]
	mu        sync.Mutex
	found     []strategies.Strategy
	searches  int
	leases    map[int]lease
}

func New(
	discover func(ctx context.Context) []strategies.Strategy,
	asked time.Duration,
	now func() time.Time,
) Router {
	return &router{
		discover:  discover,
		asked:     asked,
		now:       now,
		searching: turn.New[string](),
		leases:    make(map[int]lease),
	}
}

func (r *router) Open(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	began := r.wallClock()
	known, err := r.known(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	granted, err := open(ctx, known, port, protocol, r.asked)
	if err == nil {
		r.change(port, func(l lease) lease { return l.granted(began, granted) })
		return nil
	}
	r.change(port, func(l lease) lease { return l.refused(began, r.asked, err) })
	if ctx.Err() == nil {
		r.forget()
	}
	return fmt.Errorf("%w: %w", ErrRefused, errors.Join(err, ctx.Err()))
}

func (r *router) known(
	ctx context.Context,
) ([]strategies.Strategy, error) {
	_, seen := r.kept()
	done, err := r.searching.Take(ctx, wholeNetwork)
	if err != nil {
		return nil, err
	}
	defer done()
	known, searches := r.kept()
	if len(known) > 0 || searches != seen {
		return known, nil
	}
	known = r.discover(ctx)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.keep(known)
	return known, nil
}

func (r *router) kept() (found []strategies.Strategy, searches int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.found, r.searches
}

func (r *router) keep(
	found []strategies.Strategy,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.found = found
	r.searches++
}

func (r *router) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.found = nil
}

func (r *router) Close(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	began := r.wallClock()
	r.change(port, func(l lease) lease { return l.closing(began) })
	known, err := r.known(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	err = reverse(ctx, known, port, protocol)
	if err == nil {
		r.Clear(port)
		return nil
	}
	if r.isTold(port) {
		return fmt.Errorf("%w: %w", ErrRefusedAgain, err)
	}
	r.change(port, lease.told)
	return fmt.Errorf("%w: %w", ErrRefused, errors.Join(err, ctx.Err()))
}

func (r *router) isTold(
	port int,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.leases[port].isTold
}

func open(
	ctx context.Context,
	known []strategies.Strategy,
	port int,
	protocol netbridge.Protocol,
	asked time.Duration,
) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	if len(known) == 0 {
		return 0, errNoneFound
	}
	var refused []error
	for _, s := range known {
		granted, err := s.Forward(ctx, port, protocol, asked)
		if err == nil {
			return granted, nil
		}
		refused = append(refused, err)
	}
	return 0, errors.Join(refused...)
}

func reverse(
	ctx context.Context,
	known []strategies.Strategy,
	port int,
	protocol netbridge.Protocol,
) error {
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	if len(known) == 0 {
		return errNoneFound
	}
	var refused []error
	for _, s := range known {
		refused = append(refused, s.Reverse(ctx, port, protocol))
	}
	return errors.Join(refused...)
}

func (r *router) Clear(
	port int,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.leases[port] = lease{}
}

func (r *router) change(
	port int,
	next func(l lease) lease,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, known := r.leases[port]
	if !known {
		current = leftBehind(r.wallClock(), r.asked)
	}
	r.leases[port] = next(current)
}

func (r *router) IsOpen(
	port int,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wallClock().Before(r.leases[port].openUntil)
}

func (r *router) MayBeOpen(
	port int,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, known := r.leases[port]
	return !known || r.wallClock().Before(current.goneBy)
}

func (r *router) IsDue(
	port int,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.wallClock().Before(r.leases[port].askAgainAt)
}

func (r *router) wallClock() time.Time {
	return r.now().Round(0)
}
