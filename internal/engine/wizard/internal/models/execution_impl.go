package models

import (
	"context"
	"sync"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type ExecutionImpl struct {
	events  chan Event
	done    chan struct{}
	outcome domainRuntime.ExecutionOutcome
	mu      sync.RWMutex
	program Event
	known   chan struct{}
	halted  chan struct{}
	halt    sync.Once
}

func NewExecution() *ExecutionImpl {
	return &ExecutionImpl{
		events: make(chan Event, 16),
		done:   make(chan struct{}),
		known:  make(chan struct{}),
		halted: make(chan struct{}),
	}
}

func (e *ExecutionImpl) Events() <-chan Event {
	return e.events
}

func (e *ExecutionImpl) Done() <-chan struct{} {
	return e.done
}

func (e *ExecutionImpl) Outcome() domainRuntime.ExecutionOutcome {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.outcome
}

func (e *ExecutionImpl) Emit(
	ev Event,
) {
	if ev.Kind == EventKindStepProgress && len(e.events) >= cap(e.events)/2 {
		return
	}
	e.track(ev)
	select {
	case e.events <- ev:
	default:
	}
}

func (e *ExecutionImpl) Deliver(
	ev Event,
) {
	e.events <- ev
}

func (e *ExecutionImpl) track(
	ev Event,
) {
	e.mu.Lock()
	defer e.mu.Unlock()
	hasProgram := e.program.PID > 0
	if ev.Kind == EventKindPID && !hasProgram && ev.PID > 0 {
		e.program = ev
		close(e.known)
	}
	hasStepEnded := ev.Kind == EventKindStepCompleted || ev.Kind == EventKindStepFailed
	if hasStepEnded && hasProgram {
		e.program = Event{}
		e.known = make(chan struct{})
	}
}

func (e *ExecutionImpl) Halt() {
	e.halt.Do(func() { close(e.halted) })
}

func (e *ExecutionImpl) IsHalted() bool {
	select {
	case <-e.halted:
		return true
	default:
		return false
	}
}

func (e *ExecutionImpl) UntilHalted(
	ctx context.Context,
) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-e.halted:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

func (e *ExecutionImpl) AwaitProgram(
	ctx context.Context,
) (program Event, isRunning bool, err error) {
	for {
		e.mu.RLock()
		found, known := e.program, e.known
		e.mu.RUnlock()
		if found.PID > 0 {
			return found, true, nil
		}
		select {
		case <-known:
		case <-e.done:
			return Event{}, false, nil
		case <-ctx.Done():
			return Event{}, false, ctx.Err()
		}
	}
}

// Finish sets the outcome, emits EventKindEnded (best-effort), then closes
// the Events and Done channels. Outcome() is always valid after Finish returns
// regardless of whether EventKindEnded was delivered — use it as the authoritative
// completion signal if the events channel may have been full.
func (e *ExecutionImpl) Finish(
	outcome domainRuntime.ExecutionOutcome,
) {
	e.mu.Lock()
	e.outcome = outcome
	e.mu.Unlock()
	select {
	case e.events <- Event{Kind: EventKindEnded, Outcome: outcome}:
	default:
	}
	close(e.events)
	close(e.done)
}
