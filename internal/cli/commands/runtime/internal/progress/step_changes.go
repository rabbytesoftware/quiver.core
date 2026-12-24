package runtime

import (
	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
)

type stepChanges map[int]string

func (c stepChanges) reportRun(
	run *apidto.RunRecordDTO,
	show show,
) {
	if run == nil {
		return
	}
	c.report(run.Steps, show)
}

func (c stepChanges) report(
	steps []apidto.StepProgressDTO,
	show show,
) {
	for _, step := range steps {
		if c[step.Index] == step.Status {
			continue
		}
		c[step.Index] = step.Status
		show(lifecycle.StepTitle(step), stepState(step.Status))
	}
}
