package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

// RestartExecution replaces the running execution's steps with fresh, pending
// ones and keeps everything else about the run: its id, method, variables and
// workdir. Its event is named as a step advance on purpose, so the step
// progress subscribers republish the reset snapshot without a topic of their own.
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

func (c RestartExecution) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	restarted := *current.Execution
	restarted.Steps = initialSteps(c.Steps)
	restarted.Surface = nil
	restarted.Family = domainRuntime.Family{}

	next := *current
	next.Execution = &restarted
	return next
}
