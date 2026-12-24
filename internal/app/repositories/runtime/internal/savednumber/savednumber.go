package savednumber

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const (
	theFirst = 1
	theLast  = 0
)

func SavedAt(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	pid int,
) (time.Time, error) {
	var at time.Time
	err := axRuntime.Replay(ctx, ns.String(), theFirst, theLast, func(
		_ context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		at = savedAfter(evt, pid, at)
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("saved number: events of %s: %w", ns, err)
	}
	return at, nil
}

func savedAfter(
	evt asynxModels.Event[domainRuntime.ArrowRuntime],
	pid int,
	before time.Time,
) time.Time {
	isSaved := numberOf(evt.Aggregate) == pid && numberOf(evt.PreviousAggregate) != pid
	if !isSaved {
		return before
	}
	if isOfAStopStep(evt.Aggregate) {
		return time.Time{}
	}
	return evt.OccurredAt
}

func numberOf(
	rt domainRuntime.ArrowRuntime,
) int {
	if rt.Process != nil && rt.Process.PID > 0 {
		return rt.Process.PID
	}
	if rt.Execution == nil {
		return 0
	}
	return rt.Execution.PID
}

func isOfAStopStep(
	rt domainRuntime.ArrowRuntime,
) bool {
	isKnownBeside := rt.Process != nil && rt.Process.PID > 0
	if isKnownBeside || rt.Execution == nil || rt.Execution.Method != domain.MethodStop {
		return false
	}
	return slices.ContainsFunc(rt.Execution.Steps, func(
		progress domainRuntime.StepProgress,
	) bool {
		return progress.Step.Type() == domainStep.StepTypeRun && progress.Status != domainRuntime.StepStatusPending
	})
}
