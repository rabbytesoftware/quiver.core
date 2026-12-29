package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type EndStoppedRun struct {
	Namespace   domain.Namespace
	ExecutionID string
}

func (c EndStoppedRun) AggregateID() string {
	return c.Namespace.String()
}

func (c EndStoppedRun) EventName() string {
	return "runtime.stopped." + c.Namespace.String()
}

func (c EndStoppedRun) ShouldSnapshot() bool {
	return true
}

func (c EndStoppedRun) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if err := requireRun("end stopped", current, c.ExecutionID); err != nil {
		return err
	}
	if current.Execution.ID == c.ExecutionID {
		return superseded("end stopped")
	}
	return nil
}

func (c EndStoppedRun) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.Run(c.ExecutionID)
	run.IsOver = true
	run.Surface = nil
	return withoutProgram(current, run)
}
