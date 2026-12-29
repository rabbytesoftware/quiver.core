package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

var runs = domainStep.NewRunStep("Go", "go", false, "", true)

func TestStepChange_ChangesOnlyItsStep(
	t *testing.T,
) {
	message, note := "exit status 2", "skipped"
	tests := map[string]struct {
		step   domainStep.Step
		status domainRuntime.StepStatus
	}{
		"failed run step":    {runs, domainRuntime.StepStatusFailed},
		"succeeded run step": {runs, domainRuntime.StepStatusCompleted},
		"unknown step":       {nil, domainRuntime.StepStatusFailed},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			before := initialSteps([]domainStep.Step{runs, tc.step})
			change := stepChange{Status: tc.status, Error: &message, Note: &note}

			got := change.at(before, 1)

			want := domainRuntime.StepProgress{Index: 1, Step: tc.step, Status: tc.status, Error: &message, Note: &note}
			assert.Equal(t, []domainRuntime.StepProgress{before[0], want}, got)
			assert.Equal(t, domainRuntime.StepStatusPending, before[1].Status)
		})
	}
}
