package models

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type EventKind string

const (
	EventKindStepStarted   EventKind = "step.started"
	EventKindStepCompleted EventKind = "step.completed"
	EventKindStepFailed    EventKind = "step.failed"
	EventKindPID           EventKind = "pid"
	EventKindLeft          EventKind = "left"
	EventKindUnended       EventKind = "unended"
	EventKindEnded         EventKind = "ended"
	EventKindSurface       EventKind = "surface"
	EventKindSurfaceClosed EventKind = "surface.closed"
)

type Event struct {
	Kind      EventKind
	StepIndex int
	Process   domainRuntime.Process
	Left      []domainRuntime.ProcessID
	Err       error
	Printed   Passage
	Note      string
	Outcome   domainRuntime.ExecutionOutcome
	Surface   *domainRuntime.Surface
	Saved     chan<- error
}

func (e Event) Answer(
	err error,
) {
	if e.Saved != nil {
		e.Saved <- err
	}
}

func (e Event) Writers() []domainRuntime.ProcessID {
	return slices.Concat(e.Process.Known(), e.Left)
}
