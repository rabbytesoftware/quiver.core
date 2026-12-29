package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type AdvanceSide struct {
	Namespace   domain.Namespace
	ExecutionID string
	StepIndex   int
	ToStatus    domainRuntime.StepStatus
	Error       *string
	Note        *string
	Process     domainRuntime.Process
}

func (c AdvanceSide) AggregateID() string {
	return c.Namespace.String()
}

func (c AdvanceSide) EventName() string {
	return "runtime.side_advanced." + c.Namespace.String()
}

func (c AdvanceSide) ShouldSnapshot() bool {
	return true
}

func (c AdvanceSide) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if err := requireSideRun("advance side step", current, c.ExecutionID); err != nil {
		return err
	}
	if c.StepIndex < 0 || c.StepIndex >= len(current.SideRun.Steps) {
		return fmt.Errorf("advance side step: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c AdvanceSide) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := *current.SideRun
	run.Steps = stepChange{
		Status: c.ToStatus,
		Error:  c.Error,
		Note:   c.Note,
	}.at(run.Steps, c.StepIndex)
	run.Family = c.Process.Family

	next := *current
	next.SideRun = &run
	return next
}
