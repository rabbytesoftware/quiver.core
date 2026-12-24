package mocks

import (
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type LiveExecution struct {
	events  chan wizard.Event
	done    chan struct{}
	outcome domainRuntime.ExecutionOutcome
}

func NewLiveExecution() *LiveExecution {
	return &LiveExecution{events: make(chan wizard.Event), done: make(chan struct{})}
}

func (e *LiveExecution) End(
	outcome domainRuntime.ExecutionOutcome,
) {
	e.outcome = outcome
	close(e.events)
	close(e.done)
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
