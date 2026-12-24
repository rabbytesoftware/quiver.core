package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

type BrokenReadModel struct {
	store.PortStore
	Err error
}

func (b *BrokenReadModel) FindByPort(
	_ context.Context,
	_ int,
) (*ports.PortAllocation, error) {
	return nil, b.Err
}

func (b *BrokenReadModel) FindByOwner(
	_ context.Context,
	_ string,
) ([]ports.PortAllocation, error) {
	return nil, b.Err
}

func (b *BrokenReadModel) FindByName(
	_ context.Context,
	_ string,
	_ string,
) (*ports.PortAllocation, error) {
	return nil, b.Err
}

func (b *BrokenReadModel) FindAll(
	_ context.Context,
) ([]ports.PortAllocation, error) {
	return nil, b.Err
}

func (b *BrokenReadModel) Save(
	_ context.Context,
	_ ports.PortAllocation,
) error {
	return b.Err
}

func (b *BrokenReadModel) Delete(
	_ context.Context,
	_ int,
) error {
	return b.Err
}
