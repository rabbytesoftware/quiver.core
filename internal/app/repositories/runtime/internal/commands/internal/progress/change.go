package commands

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type stepChange struct {
	status domainRuntime.StepStatus
	err    *string
	note   *string
	output string
}

func advanced(
	run domainRuntime.Execution,
	index int,
	change stepChange,
) domainRuntime.Execution {
	run.Steps = slices.Clone(run.Steps)
	progress := &run.Steps[index]
	progress.Status = change.status
	progress.Error = change.err
	progress.Note = change.note
	progress.Output = change.outputOf(progress.Step)
	return run
}

func (c stepChange) outputOf(
	step domainStep.Step,
) string {
	failedRun := c.status == domainRuntime.StepStatusFailed && step != nil && step.Type() == domainStep.StepTypeRun
	if !failedRun {
		return ""
	}
	return c.output
}
