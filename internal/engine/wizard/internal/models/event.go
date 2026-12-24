package models

import (
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type EventKind string

const (
	EventKindStepStarted   EventKind = "step.started"
	EventKindStepCompleted EventKind = "step.completed"
	EventKindStepFailed    EventKind = "step.failed"
	EventKindPID           EventKind = "pid"
	EventKindEnded         EventKind = "ended"
	EventKindSurface       EventKind = "surface"
	// EventKindSurfaceClosed says the run that opened the surface has ended.
	EventKindSurfaceClosed EventKind = "surface.closed"
)

type Event struct {
	Kind      EventKind
	StepIndex int
	Process   domainRuntime.ProcessID
	Err       error
	Printed   Passage
	Note      string
	Outcome   domainRuntime.ExecutionOutcome
	Surface   *domainRuntime.Surface
}
