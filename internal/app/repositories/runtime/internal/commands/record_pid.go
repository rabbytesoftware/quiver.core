package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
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

func (c RecordPID) ShouldSnapshot() bool {
	return true
}

func (c RecordPID) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	return row.RequireRun("record pid", current, c.ExecutionID)
}

func (c RecordPID) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.Run(c.ExecutionID)
	run.ProcessID, run.Family = c.Process.ProcessID, c.Process.Family

	next := row.WithRun(current, run)
	isStopped := current.Execution.ID != run.ID
	if isStopped || current.State == domain.ArrowStateRunning {
		process := c.Process
		process.HasInterface = process.HasInterface || run.HasInterface()
		next.Process = &process
	}
	return next
}
