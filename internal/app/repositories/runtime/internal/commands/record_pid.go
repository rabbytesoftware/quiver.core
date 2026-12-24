package commands

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RecordPID struct {
	Namespace   domain.Namespace
	ExecutionID string
	PID         int
	StartedAt   time.Time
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

func (c RecordPID) Validate(current *domainRuntime.ArrowRuntime) error {
	return requireCurrentExecution("record pid", current, c.ExecutionID)
}

func (c RecordPID) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.Execution
	run.PID = c.PID
	run.StartedAt = c.StartedAt

	next := *current
	next.Execution = &run
	if current.State != domain.ArrowStateRunning {
		return next
	}
	next.Process = &domainRuntime.Process{PID: c.PID, StartedAt: c.StartedAt, HasInterface: run.HasInterface()}
	return next
}
