package lifecycle

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type turnedRuntime struct {
	Runtime

	turns turn.Turn[string]
}

func newTurnedRuntime(
	runtime Runtime,
) *turnedRuntime {
	return &turnedRuntime{Runtime: runtime, turns: turn.New[string]()}
}

func (r *turnedRuntime) BeginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return r.inTurn(ctx, order.JobID, func() error { return r.Runtime.BeginInstall(context.WithoutCancel(ctx), order) })
}

func (r *turnedRuntime) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return r.inTurn(ctx, order.JobID, func() error { return r.Runtime.BeginUpdate(context.WithoutCancel(ctx), order) })
}

func (r *turnedRuntime) inTurn(
	ctx context.Context,
	jobID string,
	work func() error,
) error {
	done, err := r.turns.Take(ctx, jobID)
	if err != nil {
		return fmt.Errorf("wait for the turn of %s: %w", jobID, context.Cause(ctx))
	}
	defer done()
	return work()
}
