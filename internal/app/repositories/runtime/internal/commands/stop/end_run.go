package stop

import (
	"cmp"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type EndRun struct {
	Namespace   domain.Namespace
	ExecutionID string
	Unended     *domainRuntime.Process
}

func (c EndRun) AggregateID() string {
	return c.Namespace.String()
}

func (c EndRun) EventName() string {
	return "runtime.stopped." + c.Namespace.String()
}

func (c EndRun) ShouldSnapshot() bool {
	return true
}

func (c EndRun) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if err := row.RequireRun("end stopped", current, c.ExecutionID); err != nil {
		return err
	}
	if current.Execution.ID == c.ExecutionID {
		return row.Superseded("end stopped")
	}
	return nil
}

func (c EndRun) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.Run(c.ExecutionID)
	run.IsOver = true
	run.Surface = nil
	next := row.WithoutProgram(current, run)
	next.Unended = cmp.Or(c.Unended, current.Unended)
	return next
}
