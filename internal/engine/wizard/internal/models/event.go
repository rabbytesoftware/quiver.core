package models

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type EventKind string

const (
	EventKindStepStarted   EventKind = "step.started"
	EventKindStepCompleted EventKind = "step.completed"
	EventKindStepFailed    EventKind = "step.failed"
	EventKindPID           EventKind = "pid"
	EventKindUnended       EventKind = "unended"
	EventKindEnded         EventKind = "ended"
	EventKindSurface       EventKind = "surface"
	// EventKindSurfaceClosed says the run that opened the surface has ended.
	EventKindSurfaceClosed EventKind = "surface.closed"
)

type Event struct {
	Kind      EventKind
	StepIndex int
	Process   domainRuntime.Process
	Err       error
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
