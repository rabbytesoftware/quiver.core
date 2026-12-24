package progress_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/progress"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

var (
	runs    = domainStep.NewRunStep("Go", "go", false, "", true)
	fetches = domainStep.NewFetchStep("Get", "https://example.com/a", "a", "", "", true)
)

func TestAt_OnlyAFailedRunStep_KeepsItsLastLines(
	t *testing.T,
) {
	message, note := "exit status 2", "skipped"
	tests := map[string]struct {
		step   domainStep.Step
		status domainRuntime.StepStatus
		want   string
	}{
		"failed run step":    {runs, domainRuntime.StepStatusFailed, "no such file\n"},
		"succeeded run step": {runs, domainRuntime.StepStatusCompleted, ""},
		"failed fetch step":  {fetches, domainRuntime.StepStatusFailed, ""},
		"unknown step":       {nil, domainRuntime.StepStatusFailed, ""},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			before := progress.Initial([]domainStep.Step{runs, tc.step})
			change := progress.Change{Status: tc.status, Error: &message, Note: &note, Output: "no such file\n"}

			got := change.At(before, 1)

			want := domainRuntime.StepProgress{Index: 1, Step: tc.step, Status: tc.status, Error: &message, Note: &note, Output: tc.want}
			assert.Equal(t, []domainRuntime.StepProgress{before[0], want}, got)
			assert.Equal(t, domainRuntime.StepStatusPending, before[1].Status)
		})
	}
}
