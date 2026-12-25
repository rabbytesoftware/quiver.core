package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/turn"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type turnedRuntime struct {
	Runtime

	turns *turn.Turns
}

func newTurnedRuntime(
	runtime Runtime,
) *turnedRuntime {
	return &turnedRuntime{Runtime: runtime, turns: turn.New()}
}

func (r *turnedRuntime) BeginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return r.turns.Take(ctx, order.JobID, func() error { return r.Runtime.BeginInstall(context.WithoutCancel(ctx), order) })
}

func (r *turnedRuntime) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return r.turns.Take(ctx, order.JobID, func() error { return r.Runtime.BeginUpdate(context.WithoutCancel(ctx), order) })
}
