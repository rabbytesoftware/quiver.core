package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RecordPID struct {
	Namespace   domain.Namespace
	ExecutionID string
	Process     domainRuntime.Process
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
	return requireRun("record pid", current, c.ExecutionID)
}

func (c RecordPID) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	run := *current.Run(c.ExecutionID)
	run.Family = c.Process.Family

	next := withRun(current, run)
	isStopped := current.Execution.ID != run.ID
	if isStopped || current.State == domain.ArrowStateRunning {
		process := c.Process
		process.HasInterface = process.HasInterface || run.HasInterface()
		next.Process = &process
	}
	return next
}
