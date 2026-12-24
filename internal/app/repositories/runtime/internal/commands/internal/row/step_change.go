package row

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type StepChange struct {
	Status domainRuntime.StepStatus
	Error  *string
	Note   *string
	Output string
}

func (c StepChange) At(
	steps []domainRuntime.StepProgress,
	index int,
) []domainRuntime.StepProgress {
	steps = slices.Clone(steps)
	step := &steps[index]
	step.Status = c.Status
	step.Error = c.Error
	step.Note = c.Note
	step.Output = c.outputOf(step.Step)
	return steps
}

func (c StepChange) outputOf(
	step domainStep.Step,
) string {
	failedRun := c.Status == domainRuntime.StepStatusFailed && step != nil && step.Type() == domainStep.StepTypeRun
	if !failedRun {
		return ""
	}
	return c.Output
}
