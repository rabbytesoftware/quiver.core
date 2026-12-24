package progress_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/progress"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestInitial_EveryStepWaits(
	t *testing.T,
) {
	assert.Equal(t, []domainRuntime.StepProgress{
		{Index: 0, Step: runs, Status: domainRuntime.StepStatusPending},
		{Index: 1, Step: fetches, Status: domainRuntime.StepStatusPending},
	}, progress.Initial([]domainStep.Step{runs, fetches}))
	assert.Empty(t, progress.Initial(nil))
}

func TestReturn_SaysHowTheRunEnded(
	t *testing.T,
) {
	run := domainRuntime.Execution{
		ID:        "main",
		Method:    "backup",
		Steps:     progress.Initial([]domainStep.Step{runs}),
		Variables: map[string]string{"A": "b"},
	}

	assert.Equal(t, &domainRuntime.Return{
		ExecutionID: "main",
		Method:      "backup",
		Outcome:     domainRuntime.ExecutionOutcomeFailed,
		Steps:       run.Steps,
		Variables:   run.Variables,
	}, progress.Return(run, domainRuntime.ExecutionOutcomeFailed))
}
