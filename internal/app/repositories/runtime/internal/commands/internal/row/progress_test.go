package row_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestPending_EveryStepWaits(
	t *testing.T,
) {
	assert.Equal(t, []domainRuntime.StepProgress{
		{Index: 0, Step: runs, Status: domainRuntime.StepStatusPending},
		{Index: 1, Step: fetches, Status: domainRuntime.StepStatusPending},
	}, row.Pending([]domainStep.Step{runs, fetches}))
	assert.Empty(t, row.Pending(nil))
}

func TestReturn_SaysHowTheRunEnded(
	t *testing.T,
) {
	run := domainRuntime.Execution{
		ID:        "main",
		Method:    "backup",
		Steps:     row.Pending([]domainStep.Step{runs}),
		Variables: map[string]string{"A": "b"},
		JobID:     "job-1",
	}

	assert.Equal(t, &domainRuntime.Return{
		ExecutionID: "main",
		Method:      "backup",
		Outcome:     domainRuntime.ExecutionOutcomeFailed,
		Steps:       run.Steps,
		Variables:   run.Variables,
		JobID:       "job-1",
	}, row.Return(run, domainRuntime.ExecutionOutcomeFailed))
}
