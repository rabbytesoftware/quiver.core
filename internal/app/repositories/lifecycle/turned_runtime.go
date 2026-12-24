package lifecycle

import (
	"context"
	"sync"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type turnedRuntime struct {
	Runtime
	turn sync.RWMutex
}

func (r *turnedRuntime) BeginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	r.turn.RLock()
	defer r.turn.RUnlock()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return r.Runtime.BeginInstall(ctx, order)
}

func (r *turnedRuntime) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	r.turn.RLock()
	defer r.turn.RUnlock()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return r.Runtime.BeginUpdate(ctx, order)
}

func (r *turnedRuntime) whileNothingBegins(
	work func() error,
) error {
	r.turn.Lock()
	defer r.turn.Unlock()
	return work()
}
