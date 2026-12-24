package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type AdvanceStep struct {
	Namespace   domain.Namespace
	ExecutionID string
	StepIndex   int
	ToStatus    domainRuntime.StepStatus
	Error       *string
	Note        *string
	Output      string
}

func (c AdvanceStep) AggregateID() string {
	return c.Namespace.String()
}

func (c AdvanceStep) EventName() string {
	return "runtime.step_advanced." + c.Namespace.String()
}

func (c AdvanceStep) ShouldSnapshot() bool {
	return true
}

func (c AdvanceStep) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if err := row.RequireRun("advance step", current, c.ExecutionID); err != nil {
		return err
	}
	if c.StepIndex < 0 || c.StepIndex >= len(current.Run(c.ExecutionID).Steps) {
		return fmt.Errorf("advance step: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c AdvanceStep) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.Run(c.ExecutionID)
	run.Steps = row.StepChange{
		Status: c.ToStatus,
		Error:  c.Error,
		Note:   c.Note,
		Output: c.Output,
	}.At(run.Steps, c.StepIndex)
	if !c.endsProgram(run.Steps[c.StepIndex].Step) {
		return row.WithRun(current, run)
	}
	return row.WithoutProgram(current, run)
}

func (c AdvanceStep) endsProgram(
	step domainStep.Step,
) bool {
	hasEnded := c.ToStatus == domainRuntime.StepStatusCompleted || c.ToStatus == domainRuntime.StepStatusFailed
	return hasEnded && step != nil && step.Type() == domainStep.StepTypeRun
}
