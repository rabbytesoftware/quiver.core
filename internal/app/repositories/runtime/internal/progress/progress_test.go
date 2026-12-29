package progress

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func stepsAt(
	status domainRuntime.StepStatus,
) []domainRuntime.StepProgress {
	return []domainRuntime.StepProgress{{Status: status, Step: domainStep.NewFetchStep("fetch", "https://x/a", "a", "", "", true)}}
}

func TestWithDownload_ShowsItOnTheRunningFetchAndLeavesTheRunAlone(
	t *testing.T,
) {
	turn := fns.Turn{State: "loading", Place: 1, Received: 5, Total: new(int64(10))}
	want := &domainRuntime.Download{State: "loading", Place: 1, Received: 5, Total: turn.Total}
	beside := &domainRuntime.Execution{Steps: stepsAt(domainRuntime.StepStatusRunning)}
	run := &domainRuntime.Execution{Steps: stepsAt(domainRuntime.StepStatusCompleted), Beside: beside}

	shown := WithDownload(run, turn)

	assert.Nil(t, shown.Steps[0].Download)
	assert.Equal(t, want, shown.Beside.Steps[0].Download)
	assert.Nil(t, beside.Steps[0].Download)
	assert.Equal(t, want, WithDownload(beside, turn).Steps[0].Download)
	assert.Nil(t, WithDownload(nil, turn))
}
