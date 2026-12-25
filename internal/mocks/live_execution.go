package mocks

import (
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type LiveExecution struct {
	events  chan wizard.Event
	done    chan struct{}
	outcome domainRuntime.ExecutionOutcome
	left    *domainRuntime.Process
}

func NewLiveExecution() *LiveExecution {
	return &LiveExecution{events: make(chan wizard.Event), done: make(chan struct{})}
}

func (e *LiveExecution) Emit(
	evt wizard.Event,
) {
	e.events <- evt
}

func (e *LiveExecution) End(
	outcome domainRuntime.ExecutionOutcome,
) {
	e.outcome = outcome
	close(e.events)
	close(e.done)
}

func (e *LiveExecution) EndLeaving(
	program domainRuntime.Process,
) {
	e.left = &program
	e.End(domainRuntime.ExecutionOutcomeFailed)
}

func (e *LiveExecution) Left() *domainRuntime.Process {
	return e.left
}

func (e *LiveExecution) Events() <-chan wizard.Event {
	return e.events
}

func (e *LiveExecution) Done() <-chan struct{} {
	return e.done
}

func (e *LiveExecution) Outcome() domainRuntime.ExecutionOutcome {
	return e.outcome
}
