package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const quitTitle = "Quit"

type BeginStop struct {
	Namespace   domain.Namespace
	ExecutionID string
	Steps       []domainStep.Step
	Variables   map[string]string
	WorkDir     string
}

func (c BeginStop) AggregateID() string  { return c.Namespace.String() }
func (c BeginStop) EventName() string    { return "runtime.begun." + c.Namespace.String() }
func (c BeginStop) ShouldSnapshot() bool { return true }

func (c BeginStop) Validate(current *domainRuntime.ArrowRuntime) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
	}
	if current.Execution != nil && current.Execution.Method == domain.MethodStop {
		return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
	}
	switch current.State { //nolint:exhaustive
	case domain.ArrowStateRunning, domain.ArrowStateDetached:
		return nil
	default:
	}
	return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
}

func (c BeginStop) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	next := carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateStopping
	next.Execution = &domainRuntime.Execution{
		ID:        c.ExecutionID,
		Method:    domain.MethodStop,
		Steps:     initialSteps(c.stepsFor(next)),
		Variables: c.Variables,
		WorkDir:   c.WorkDir,
		Stops:     next.Execution,
		Family:    domainRuntime.Family{ProcessID: idOf(next.Process)},
	}
	next.PendingDepSync = nil
	return next
}

func (c BeginStop) stepsFor(
	current domainRuntime.ArrowRuntime,
) []domainStep.Step {
	hasProgram := current.Process != nil || current.Execution != nil
	if len(c.Steps) > 0 || !hasProgram {
		return c.Steps
	}
	return []domainStep.Step{domainStep.NewSignalStep(quitTitle, domainStep.SignalKindGraceful, "", true)}
}

func idOf(
	process *domainRuntime.Process,
) domainRuntime.ProcessID {
	if process == nil {
		return domainRuntime.ProcessID{}
	}
	return process.ProcessID
}
