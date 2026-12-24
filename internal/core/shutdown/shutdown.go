// Package shutdown runs the ordered, bounded release of process resources.
//
// Every phase of a sequence runs under a deadline of its own, derived from
// context.Background(). Sharing one context across sibling phases is what lets a
// slow phase silently disable every phase after it: the first one to exhaust the
// budget hands its successors an already-dead context, and a drain handed a dead
// context returns immediately without persisting anything.
package shutdown

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// DiscardTimeout bounds the release of handles opened by a constructor that then
// failed. Nothing is in flight at construction time, so this is a guard against a
// wedged drain rather than a budget anything is expected to use.
const DiscardTimeout = 5 * time.Second

const (
	unbounded time.Duration = 0
	expired   time.Duration = -1
)

func Sequence(
	prefix string,
	phases []Phase,
) error {
	return run(prefix, phases, func(
		at int,
	) time.Duration {
		return phases[at].Timeout
	})
}

func Split(
	ctx context.Context,
	prefix string,
	phases []Phase,
) error {
	return run(prefix, phases, sharesOf(ctx, len(phases)))
}

func sharesOf(
	ctx context.Context,
	phases int,
) func(
	at int,
) time.Duration {
	first := shareOf(ctx, phases)
	hasNothingToShare := first == unbounded || first == expired
	if hasNothingToShare {
		return alike(first)
	}
	deadline, _ := ctx.Deadline()
	return func(
		at int,
	) time.Duration {
		return partOf(deadline, phases-at)
	}
}

func alike(
	share time.Duration,
) func(
	at int,
) time.Duration {
	return func(
		int,
	) time.Duration {
		return share
	}
}

func Share(
	ctx context.Context,
	parts int,
) (context.Context, context.CancelFunc) {
	share := shareOf(ctx, parts)
	if share == unbounded {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, share)
}

// CloseAll closes every closer, best effort. Used to release handles already
// opened when a later step of the same constructor fails.
func CloseAll(closers ...io.Closer) {
	for _, cl := range closers {
		_ = cl.Close()
	}
}

func run(
	prefix string,
	phases []Phase,
	budget func(
		at int,
	) time.Duration,
) (failed error) {
	for at, p := range phases {
		err := runPhase(budget(at), p.Run)
		if err == nil {
			continue
		}
		failed = errors.Join(failed, fmt.Errorf("%s: %s: %w", prefix, p.Name, err))
	}
	return failed
}

// runPhase enforces the deadline itself rather than trusting fn to observe it:
// handing a phase a context proves nothing about whether it reads one, and a
// single phase blocking on an unbounded wait would stall the whole sequence and
// stop the process from ever exiting. A phase that overruns loses its turn, not
// the shutdown.
func runPhase(
	timeout time.Duration,
	fn func(ctx context.Context) error,
) error {
	ctx, cancel := phaseContext(timeout)
	defer cancel()

	// A share that has already run out starts nothing. Phases are ordered for a
	// reason, and launching goroutines nobody waits for would run the whole
	// sequence concurrently instead.
	if err := ctx.Err(); err != nil {
		return err
	}

	done := make(chan error, 1)
	go func() { done <- fn(ctx) }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func phaseContext(
	timeout time.Duration,
) (context.Context, context.CancelFunc) {
	if timeout == unbounded {
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), timeout)
}

func shareOf(
	ctx context.Context,
	phases int,
) time.Duration {
	if phases <= 0 {
		return unbounded
	}
	if ctx.Err() != nil {
		return expired
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		return unbounded
	}

	return partOf(deadline, phases)
}

func partOf(
	deadline time.Time,
	parts int,
) time.Duration {
	part := time.Until(deadline) / time.Duration(parts)
	if part <= 0 {
		return expired
	}
	return part
}
