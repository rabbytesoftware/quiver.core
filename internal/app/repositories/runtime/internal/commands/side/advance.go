package side

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/progress"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Advance struct {
	Namespace   domain.Namespace
	ExecutionID string
	StepIndex   int
	ToStatus    domainRuntime.StepStatus
	Error       *string
	Note        *string
	Output      string
	Process     domainRuntime.Process
}

func (c Advance) AggregateID() string {
	return c.Namespace.String()
}

func (c Advance) EventName() string {
	return "runtime.side_advanced." + c.Namespace.String()
}

func (c Advance) ShouldSnapshot() bool {
	return true
}

func (c Advance) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if err := requireCurrent("advance side step", current, c.ExecutionID); err != nil {
		return err
	}
	if c.StepIndex < 0 || c.StepIndex >= len(current.SideRun.Steps) {
		return fmt.Errorf("advance side step: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c Advance) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.SideRun
	run.Steps = progress.Change{
		Status: c.ToStatus,
		Error:  c.Error,
		Note:   c.Note,
		Output: c.Output,
	}.At(run.Steps, c.StepIndex)
	run.ProcessID, run.Group = c.Process.ProcessID, c.Process.Group

	next := *current
	next.SideRun = &run
	return next
}
