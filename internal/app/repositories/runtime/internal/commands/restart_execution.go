package commands

import (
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

func (c RestartExecution) Validate(current *domainRuntime.ArrowRuntime) error {
	return requireCurrentExecution("restart execution", current, c.ExecutionID)
}

func (c RestartExecution) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	restarted := *current.Execution
	restarted.Steps = initialSteps(c.Steps)
	restarted.PID = 0
	restarted.Surface = nil
	return domainRuntime.ArrowRuntime{
		Ref:            current.Ref,
		State:          current.State,
		Execution:      &restarted,
		LastReturn:     current.LastReturn,
		PendingDepSync: current.PendingDepSync,
	}
}
