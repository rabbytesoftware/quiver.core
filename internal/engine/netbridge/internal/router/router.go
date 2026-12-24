package router

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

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
	finder *finder
	asked  time.Duration
	now    func() time.Time
	mu     sync.Mutex
	leases map[int]lease
}

func New(
	discover func(ctx context.Context) []strategies.Strategy,
	asked time.Duration,
	now func() time.Time,
) Router {
	return &router{
		finder: newFinder(discover),
		asked:  asked,
		now:    now,
		leases: make(map[int]lease),
	}
}

func (r *router) Open(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	began := r.wallClock()
	var granted time.Duration
	err := r.ask(ctx, func(known []strategies.Strategy) (err error) {
		granted, err = open(ctx, known, port, protocol, r.asked)
		return err
	})
	if err != nil {
		r.keepRefusal(port, began, err)
		return err
	}
	r.change(port, func(l lease) lease { return l.granted(began, granted) })
	return nil
}

func (r *router) keepRefusal(
	port int,
	began time.Time,
	refusal error,
) {
	r.change(port, func(l lease) lease { return l.refused(began, r.asked, refusal) })
}

func (r *router) Close(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	began := r.wallClock()
	r.change(port, func(l lease) lease { return l.closing(began) })
	exchange := func(known []strategies.Strategy) error { return reverse(ctx, known, port, protocol) }
	if r.wasTold(port, began) {
		return r.closeAgain(ctx, port, exchange)
	}
	err := r.ask(ctx, exchange)
	if err == nil {
		r.Clear(port)
		return nil
	}
	if ctx.Err() == nil {
		r.keepNotClosed(port, began)
	}
	return err
}

func (r *router) keepNotClosed(
	port int,
	began time.Time,
) {
	r.change(port, func(l lease) lease { return l.notClosed(began, r.asked) })
}

func (r *router) wasTold(
	port int,
	now time.Time,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return now.Before(r.leases[port].toldUntil)
}

func (r *router) closeAgain(
	ctx context.Context,
	port int,
	exchange func(known []strategies.Strategy) error,
) error {
	ask := r.askKnown
	if len(r.finder.known().strategies) == 0 {
		ask = r.ask
	}
	err := ask(ctx, exchange)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefusedAgain, err)
	}
	r.Clear(port)
	return nil
}

func (r *router) askKnown(
	ctx context.Context,
	exchange func(known []strategies.Strategy) error,
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return exchange(r.finder.known().strategies)
}

func (r *router) ask(
	ctx context.Context,
	exchange func(known []strategies.Strategy) error,
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	seen := r.finder.known()
	err := exchange(seen.strategies)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %w", ErrRefused, errors.Join(err, ctx.Err()))
	}
	again := exchange(r.finder.again(ctx, seen).strategies)
	if again == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrRefused, errors.Join(err, again))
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
