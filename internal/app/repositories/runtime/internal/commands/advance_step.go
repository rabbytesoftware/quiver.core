package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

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
}

func (c AdvanceStep) AggregateID() string {
	return c.Namespace.String()
}

func (c AdvanceStep) EventName() string {
	return "runtime.step_advanced." + c.Namespace.String()
}

// ShouldSnapshot is true even though this is a high-frequency command. Under
// asynx v1 a snapshot is a single upserted row, not an appended one, so
// snapshotting every step advance costs O(1) per write instead of making
// every future read slower.
func (c AdvanceStep) ShouldSnapshot() bool {
	return true
}

func (c AdvanceStep) Validate(current *domainRuntime.ArrowRuntime) error {
	if err := requireRun("advance step", current, c.ExecutionID); err != nil {
		return err
	}
	if c.StepIndex < 0 || c.StepIndex >= len(current.Run(c.ExecutionID).Steps) {
		return fmt.Errorf("advance step: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c AdvanceStep) EmitEvent(current *domainRuntime.ArrowRuntime) domainRuntime.ArrowRuntime {
	run := *current.Run(c.ExecutionID)
	run.Steps = stepChange{
		Status: c.ToStatus,
		Error:  c.Error,
		Note:   c.Note,
	}.at(run.Steps, c.StepIndex)
	if !c.endsProgram(run.Steps[c.StepIndex].Step) {
		return withRun(current, run)
	}
	return withoutProgram(current, run)
}

func (c AdvanceStep) endsProgram(
	step domainStep.Step,
) bool {
	hasEnded := c.ToStatus == domainRuntime.StepStatusCompleted || c.ToStatus == domainRuntime.StepStatusFailed
	return hasEnded && step != nil && step.Type() == domainStep.StepTypeRun
}
