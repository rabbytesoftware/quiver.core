package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RecordPID struct {
	Namespace   domain.Namespace
	ExecutionID string
	Process     domainRuntime.ProcessID
}

func (c RecordPID) AggregateID() string {
	return c.Namespace.String()
}

func (c RecordPID) EventName() string {
	return "runtime.pid_recorded." + c.Namespace.String()
}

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
	run := *current.Run(c.ExecutionID)
	run.ProcessID = c.Process

	next := withRun(current, run)
	isStopped := current.Execution.ID != run.ID
	if isStopped || current.State == domain.ArrowStateRunning {
		next.Process = &domainRuntime.Process{ProcessID: c.Process, HasInterface: run.HasInterface()}
	}
	return next
}
