package commands

import (
	"fmt"
	"slices"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

func (c AdvanceStep) Validate(
	current *domainRuntime.ArrowRuntime,
) error {
	if err := requireRun("advance step", current, c.ExecutionID); err != nil {
		return err
	}
	if c.StepIndex < 0 || c.StepIndex >= len(runOf(current, c.ExecutionID).Steps) {
		return fmt.Errorf("advance step: %w", asynxModels.ErrValidation)
	}
	return nil
}

func (c AdvanceStep) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	run := runOf(current, c.ExecutionID)
	run.Steps = slices.Clone(run.Steps)
	run.Steps[c.StepIndex].Status = c.ToStatus
	run.Steps[c.StepIndex].Error = c.Error
	run.Steps[c.StepIndex].Note = c.Note

	return domainRuntime.ArrowRuntime{
		Ref:            current.Ref,
		State:          current.State,
		Execution:      withRun(current, c.ExecutionID, &run),
		LastReturn:     current.LastReturn,
		PendingDepSync: current.PendingDepSync,
	}
}
