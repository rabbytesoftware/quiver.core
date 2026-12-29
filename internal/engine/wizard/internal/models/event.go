package models

import domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"

type EventKind string

const (
	EventKindStepStarted   EventKind = "step.started"
	EventKindStepCompleted EventKind = "step.completed"
	EventKindStepFailed    EventKind = "step.failed"
	EventKindStepProgress  EventKind = "step.progress"
	EventKindPID           EventKind = "pid"
	EventKindEnded         EventKind = "ended"
	EventKindStillRunning  EventKind = "still_running"
	EventKindDetached      EventKind = "detached"
	EventKindSurface       EventKind = "surface"
	// EventKindSurfaceClosed says the run that opened the surface has ended.
	EventKindSurfaceClosed EventKind = "surface.closed"
)

type Event struct {
	Kind      EventKind
	StepIndex int
	PID       int
	StartedAt string
	OfStopped bool
	Err       error
	Note      string
	Outcome   domainRuntime.ExecutionOutcome
	Surface   *domainRuntime.Surface
}
