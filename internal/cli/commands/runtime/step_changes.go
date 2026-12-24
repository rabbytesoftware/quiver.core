package runtime

import (
	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
)

type stepChanges map[int]string

func (c stepChanges) report(
	run *apidto.RunRecordDTO,
	show show,
) {
	if run == nil {
		return
	}
	for _, step := range run.Steps {
		if c[step.Index] == step.Status {
			continue
		}
		c[step.Index] = step.Status
		show(lifecycle.StepTitle(step), stepState(step.Status))
	}
}
