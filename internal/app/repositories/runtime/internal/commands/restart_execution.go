package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type RestartExecution struct {
	Namespace   domain.Namespace
	ExecutionID string
	Steps       []domainStep.Step
}

func (c RestartExecution) AggregateID() string {
	return c.Namespace.String()
}

func (c RestartExecution) EventName() string {
	return "runtime.step_advanced." + c.Namespace.String()
}

func (c RestartExecution) ShouldSnapshot() bool {
	return true
}

func (c RestartExecution) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	return row.RequireCurrent("restart execution", current, c.ExecutionID)
}

func (c RestartExecution) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	restarted := *current.Execution
	restarted.Steps = row.Pending(c.Steps)
	restarted.Surface = nil
	restarted.Family = domainRuntime.Family{}

	next := *current
	next.Execution = &restarted
	return next
}
