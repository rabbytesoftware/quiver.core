package stop

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const quitTitle = "Quit"

type Begin struct {
	Namespace    domain.Namespace
	ExecutionID  string
	Steps        []domainStep.Step
	StepsSkipped bool
	Variables    map[string]string
	WorkDir      string
}

func (c Begin) AggregateID() string  { return c.Namespace.String() }
func (c Begin) EventName() string    { return "runtime.begun." + c.Namespace.String() }
func (c Begin) ShouldSnapshot() bool { return true }

func (c Begin) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
	}
	if current.Execution != nil && current.Execution.Method == domain.MethodStop {
		return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
	}
	if current.State != domain.ArrowStateRunning && current.State != domain.ArrowStateDetached {
		return fmt.Errorf("begin stop: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c Begin) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := row.Carried(current)
	next.Ref = c.Namespace
	next.State = domain.ArrowStateStopping
	next.Execution = &domainRuntime.Execution{
		ID:           c.ExecutionID,
		Method:       domain.MethodStop,
		Steps:        row.Pending(c.stepsFor(next)),
		StepsSkipped: c.StepsSkipped,
		Variables:    c.variablesFor(next),
		WorkDir:      c.WorkDir,
		Stops:        next.Execution,
		Family:       domainRuntime.Family{ProcessID: idOf(next.Process)},
	}
	return next
}

func (c Begin) stepsFor(
	current domainRuntime.ArrowRuntime,
) []domainStep.Step {
	hasProgram := current.Process != nil || current.Execution != nil
	if len(c.Steps) > 0 || !hasProgram {
		return c.Steps
	}
	return []domainStep.Step{domainStep.NewSignalStep(quitTitle, domainStep.SignalKindGraceful, "", true)}
}

func (c Begin) variablesFor(
	current domainRuntime.ArrowRuntime,
) map[string]string {
	if c.Variables != nil || current.Execution == nil {
		return c.Variables
	}
	return current.Execution.Variables
}

func idOf(
	process *domainRuntime.Process,
) domainRuntime.ProcessID {
	if process == nil {
		return domainRuntime.ProcessID{}
	}
	return process.ProcessID
}
