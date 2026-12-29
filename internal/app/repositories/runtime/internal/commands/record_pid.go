package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RecordPID struct {
	Namespace   domain.Namespace
	ExecutionID string
	PID         int
	StartedAt   string
	OfStopped   bool
}

func (c RecordPID) AggregateID() string {
	return c.Namespace.String()
}

func (c RecordPID) EventName() string {
	return "runtime.pid_recorded." + c.Namespace.String()
}

// ShouldSnapshot is true even though this is a high-frequency command. Under
// asynx v1 a snapshot is a single upserted row, not an appended one, so
// snapshotting every PID record costs O(1) per write instead of making every
// future read slower.
func (c RecordPID) ShouldSnapshot() bool {
	return true
}

func (c RecordPID) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	return requireRun("record pid", current, c.ExecutionID)
}

func (c RecordPID) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := runOf(current, c.ExecutionID)
	run.PID, run.StartedAt = c.PID, c.StartedAt
	run.Stopping = c.stopped(run.Stopping)
	return domainRuntime.ArrowRuntime{
		Ref:            current.Ref,
		State:          current.State,
		Execution:      withRun(current, c.ExecutionID, &run),
		LastReturn:     current.LastReturn,
		PendingDepSync: current.PendingDepSync,
	}
}

func (c RecordPID) stopped(
	run *domainRuntime.Execution,
) *domainRuntime.Execution {
	if !c.OfStopped || run == nil {
		return run
	}
	found := *run
	found.PID, found.StartedAt = c.PID, c.StartedAt
	return &found
}
