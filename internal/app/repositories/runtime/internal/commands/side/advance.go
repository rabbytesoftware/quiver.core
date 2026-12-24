package commands

import (
	"fmt"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type AdvanceSideStep struct {
	Namespace   domain.Namespace
	ExecutionID string
	StepIndex   int
	ToStatus    domainRuntime.StepStatus
	Error       *string
	Note        *string
	Output      string
	PID         int
	StartedAt   time.Time
}

func (c AdvanceSideStep) AggregateID() string {
	return c.Namespace.String()
}

func (c AdvanceSideStep) EventName() string {
	return "runtime.side_advanced." + c.Namespace.String()
}

func (c AdvanceSideStep) ShouldSnapshot() bool {
	return true
}

func (c AdvanceSideStep) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if err := requireCurrentSide("advance side step", current, c.ExecutionID); err != nil {
		return err
	}
	if c.StepIndex < 0 || c.StepIndex >= len(current.SideRun.Steps) {
		return fmt.Errorf("advance side step: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c AdvanceSideStep) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := advanced(*current.SideRun, c.StepIndex, stepChange{
		status: c.ToStatus,
		err:    c.Error,
		note:   c.Note,
		output: c.Output,
	})
	run.PID = c.PID
	run.StartedAt = c.StartedAt

	next := *current
	next.SideRun = &run
	return next
}
