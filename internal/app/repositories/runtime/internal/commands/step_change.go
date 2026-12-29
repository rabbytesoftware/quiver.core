package commands

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type stepChange struct {
	Status domainRuntime.StepStatus
	Error  *string
	Note   *string
}

func (c stepChange) at(
	steps []domainRuntime.StepProgress,
	index int,
) []domainRuntime.StepProgress {
	steps = slices.Clone(steps)
	step := &steps[index]
	step.Status = c.Status
	step.Error = c.Error
	step.Note = c.Note
	return steps
}
