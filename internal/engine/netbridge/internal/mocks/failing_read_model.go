package mocks

import (
	"context"
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

type FailingReadModel struct {
	store.PortStore
	Err  error
	left atomic.Int64
}

func (f *FailingReadModel) FailAtRead(
	number int64,
) {
	f.left.Store(number)
}

func (f *FailingReadModel) HasFailed() bool {
	return f.left.Load() <= 0
}

func (f *FailingReadModel) refusal() error {
	if f.left.Add(-1) == 0 {
		return f.Err
	}
	return nil
}

func (f *FailingReadModel) FindByPort(
	ctx context.Context,
	port int,
) (*ports.PortAllocation, error) {
	err := f.refusal()
	if err != nil {
		return nil, err
	}
	return f.PortStore.FindByPort(ctx, port)
}

func (f *FailingReadModel) FindByOwner(
	ctx context.Context,
	owner string,
) ([]ports.PortAllocation, error) {
	err := f.refusal()
	if err != nil {
		return nil, err
	}
	return f.PortStore.FindByOwner(ctx, owner)
}

func (f *FailingReadModel) FindByName(
	ctx context.Context,
	owner string,
	name string,
) (*ports.PortAllocation, error) {
	err := f.refusal()
	if err != nil {
		return nil, err
	}
	return f.PortStore.FindByName(ctx, owner, name)
}
