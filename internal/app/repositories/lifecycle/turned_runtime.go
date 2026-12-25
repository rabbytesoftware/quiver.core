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
	turns map[string]*turn
}

func newTurnedRuntime(
	runtime Runtime,
) *turnedRuntime {
	return &turnedRuntime{Runtime: runtime, turns: map[string]*turn{}}
}

func (r *turnedRuntime) BeginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return r.inTurn(ctx, order.JobID, func() error { return r.Runtime.BeginInstall(ctx, order) })
}

func (r *turnedRuntime) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	return r.inTurn(ctx, order.JobID, func() error { return r.Runtime.BeginUpdate(ctx, order) })
}

func (r *turnedRuntime) inTurn(
	ctx context.Context,
	jobID string,
	work func() error,
) error {
	held := r.share(jobID)
	defer r.leave(jobID)
	select {
	case held <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("wait for the turn of %s: %w", jobID, context.Cause(ctx))
	}
	defer func() { <-held }()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return work()
}

func (r *turnedRuntime) share(
	jobID string,
) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.turns[jobID] == nil {
		r.turns[jobID] = &turn{held: make(chan struct{}, 1)}
	}
	r.turns[jobID].shared++
	return r.turns[jobID].held
}

func (r *turnedRuntime) leave(
	jobID string,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.turns[jobID].shared--
	if r.turns[jobID].shared == 0 {
		delete(r.turns, jobID)
	}
}
