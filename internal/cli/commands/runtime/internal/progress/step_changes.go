package progress

import (
	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/cli/tui/component"
)

type StepChanges map[int]string

func (c StepChanges) ReportRun(
	run *apidto.RunRecordDTO,
	show Show,
) {
	if run == nil {
		return
	}
	c.Report(run.Steps, show)
}

func (c StepChanges) Report(
	steps []apidto.StepProgressDTO,
	show Show,
) {
	for _, step := range steps {
		if c[step.Index] == step.Status {
			continue
		}
		c[step.Index] = step.Status
		show(lifecycle.StepTitle(step), StepState(step.Status))
	}
}

func StepState(
	status string,
) component.StepState {
	switch status {
	case "running":
		return component.StepRunning
	case "success", "succeeded", "done":
		return component.StepDone
	case "failed":
		return component.StepFailed
	}

	return component.StepPending
}
