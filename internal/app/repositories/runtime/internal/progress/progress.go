package progress

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func WithDownload(
	run *domainRuntime.Execution,
	turn fns.Turn,
) *domainRuntime.Execution {
	if run == nil {
		return nil
	}
	shown := *run
	fetching := slices.IndexFunc(run.Steps, isFetching)
	if fetching < 0 {
		shown.Beside = WithDownload(run.Beside, turn)
		return &shown
	}
	shown.Steps = slices.Clone(run.Steps)
	shown.Steps[fetching].Download = &domainRuntime.Download{
		State:    string(turn.State),
		Place:    turn.Place,
		Received: turn.Received,
		Total:    turn.Total,
	}
	return &shown
}

func isFetching(
	step domainRuntime.StepProgress,
) bool {
	_, isFetch := step.Step.(domainStep.FetchStep)
	return isFetch && step.Status == domainRuntime.StepStatusRunning
}
