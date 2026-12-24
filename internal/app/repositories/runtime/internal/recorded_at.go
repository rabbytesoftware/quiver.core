package runtimeinternal

import (
	"context"
	"fmt"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	theFirst = 1
	theLast  = 0
)

func recordedAt(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	pid int,
) (at time.Time, err error) {
	err = axRuntime.Replay(ctx, ns.String(), theFirst, theLast, func(
		_ context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		if numberOf(evt.Aggregate) == pid && numberOf(evt.PreviousAggregate) != pid {
			at = evt.OccurredAt
		}
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("runtime: events of %s: %w", ns, err)
	}
	return at, nil
}

func numberOf(
	rt domainRuntime.ArrowRuntime,
) int {
	if rt.Process != nil && rt.Process.PID > 0 {
		return rt.Process.PID
	}
	return processOf(rt.Execution).PID
}
