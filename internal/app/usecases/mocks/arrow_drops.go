package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockArrowDrops struct {
	MarkDroppedFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkNeededFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockArrowDrops) MarkDropped(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.MarkDroppedFn == nil {
		return nil
	}
	return m.MarkDroppedFn(ctx, ns)
}

func (m *MockArrowDrops) MarkNeeded(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.MarkNeededFn == nil {
		return nil
	}
	return m.MarkNeededFn(ctx, ns)
}
