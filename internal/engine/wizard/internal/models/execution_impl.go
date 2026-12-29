package models

import (
	"context"
	"sync"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	eventsOfAStep  = 8
	eventsOfTheEnd = 2
)

type ExecutionImpl struct {
	events chan Event
	saved  chan error
	done   chan struct{}

	mu       sync.RWMutex
	halted   chan struct{}
	verdict  chan struct{}
	halts    int
	isParked bool
	isUpheld bool
	outcome  domainRuntime.ExecutionOutcome
	left     *domainRuntime.Process
	process  domainRuntime.Process
	recorded chan struct{}
}

func NewExecution(
	steps int,
) *ExecutionImpl {
	return &ExecutionImpl{
		events:   make(chan Event, steps*eventsOfAStep+eventsOfTheEnd),
		done:     make(chan struct{}),
		saved:    make(chan error, 1),
		halted:   make(chan struct{}),
		verdict:  make(chan struct{}),
		recorded: make(chan struct{}),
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

func (e *ExecutionImpl) Left() *domainRuntime.Process {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.left
}

func (e *ExecutionImpl) Emit(
	ev Event,
) {
	e.note(ev)
	e.events <- ev
}

func (e *ExecutionImpl) Record(
	ctx context.Context,
	process domainRuntime.Process,
) error {
	saved := make(chan error, 1)
	e.Emit(Event{Kind: EventKindPID, Process: process, Saved: saved})
	select {
	case err := <-saved:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *ExecutionImpl) note(
	ev Event,
) {
	if ev.Kind != EventKindPID && ev.Kind != EventKindStepCompleted && ev.Kind != EventKindStepFailed {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if ev.Process.IsIdentified() && e.process.IsIdentified() {
		return
	}
	e.process = ev.Process
	e.tell()
}

func (e *ExecutionImpl) tell() {
	close(e.recorded)
	e.recorded = make(chan struct{})
}

func (e *ExecutionImpl) Leave(
	process *domainRuntime.Process,
) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.left = process
}

func (e *ExecutionImpl) Finish(
	outcome domainRuntime.ExecutionOutcome,
) {
	e.finish(outcome)
	e.events <- Event{Kind: EventKindEnded, Outcome: outcome, Saved: e.saved}
	e.Release()
}

func (e *ExecutionImpl) finish(
	outcome domainRuntime.ExecutionOutcome,
) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.outcome = outcome
}

func (e *ExecutionImpl) Release() {
	close(e.events)
	close(e.done)
}

func (e *ExecutionImpl) Halted() <-chan struct{} {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.halted
}

func (e *ExecutionImpl) Halt() domainRuntime.Process {
	e.hold()
	process, recorded := e.current()
	for recorded != nil && e.awaits(recorded) {
		process, recorded = e.current()
	}
	return process
}

func (e *ExecutionImpl) hold() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.halts++
	if e.halts == 1 {
		close(e.halted)
	}
}

func (e *ExecutionImpl) Lift() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.halts--
	if e.halts > 0 || e.isUpheld {
		return
	}
	close(e.verdict)
	e.halted, e.verdict, e.isParked = make(chan struct{}), make(chan struct{}), false
}

func (e *ExecutionImpl) Uphold() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.isUpheld {
		return
	}
	e.isUpheld = true
	close(e.verdict)
}

func (e *ExecutionImpl) AwaitVerdict(
	ctx context.Context,
) (isLifted bool) {
	verdict := e.park()
	if verdict == nil {
		return true
	}
	select {
	case <-verdict:
	case <-ctx.Done():
	}
	return !e.isHeld()
}

func (e *ExecutionImpl) park() <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.halts == 0 && !e.isUpheld {
		return nil
	}
	e.isParked = true
	e.tell()
	return e.verdict
}

func (e *ExecutionImpl) isHeld() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.halts > 0 || e.isUpheld
}

func (e *ExecutionImpl) AwaitSaved(
	ctx context.Context,
) error {
	select {
	case err := <-e.saved:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *ExecutionImpl) current() (domainRuntime.Process, <-chan struct{}) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.process.IsIdentified() || e.isParked {
		return e.process, nil
	}
	return e.process, e.recorded
}

func (e *ExecutionImpl) awaits(
	recorded <-chan struct{},
) bool {
	select {
	case <-e.done:
		return false
	case <-recorded:
		return true
	}
}
