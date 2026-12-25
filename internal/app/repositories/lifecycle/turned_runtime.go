package lifecycle

import (
	"context"
	"fmt"
	"sync"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type turnedRuntime struct {
	Runtime

	mu    sync.Mutex
	turns map[string]chan struct{}
}

func newTurnedRuntime(
	runtime Runtime,
) *turnedRuntime {
	return &turnedRuntime{Runtime: runtime, turns: map[string]chan struct{}{}}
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
	turn := r.turnOf(jobID)
	select {
	case turn <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("wait for the turn of %s: %w", jobID, context.Cause(ctx))
	}
	defer func() { <-turn }()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return work()
}

func (r *turnedRuntime) turnOf(
	jobID string,
) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.turns[jobID] == nil {
		r.turns[jobID] = make(chan struct{}, 1)
	}
	return r.turns[jobID]
}
