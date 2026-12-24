package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestAdvanceStep_OnlyAFailedRunStep_KeepsItsLastLines(
	t *testing.T,
) {
	fetch := []domainRuntime.StepProgress{{Step: domainStep.NewFetchStep("Get", "https://example.com/a", "a", "", "", true)}}
	tests := map[string]struct {
		steps  []domainRuntime.StepProgress
		status domainRuntime.StepStatus
		want   string
	}{
		"failed run step":    {shellSteps(), domainRuntime.StepStatusFailed, "no such file\n"},
		"succeeded run step": {shellSteps(), domainRuntime.StepStatusCompleted, ""},
		"failed fetch step":  {fetch, domainRuntime.StepStatusFailed, ""},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
			row.Execution.Steps = tc.steps

			got := commands.AdvanceStep{ExecutionID: "main", ToStatus: tc.status, Output: "no such file\n"}.EmitEvent(&row)

			require.Len(t, got.Execution.Steps, 1)
			assert.Equal(t, tc.want, got.Execution.Steps[0].Output)
			assert.Equal(t, tc.status, got.Execution.Steps[0].Status)
			assert.Empty(t, tc.steps[0].Output)
		})
	}
}
