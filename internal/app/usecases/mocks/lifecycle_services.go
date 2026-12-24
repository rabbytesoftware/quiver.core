package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockLifecycle) Methods(
	ctx context.Context,
	arrow domain.Arrow,
) ([]domain.MethodEntry, error) {
	if m.MethodsFn != nil {
		return m.MethodsFn(ctx, arrow)
	}
	return nil, nil
}

func (m *MockLifecycle) StopUnneededServices(
	ctx context.Context,
) {
	if m.StopUnneededFn != nil {
		m.StopUnneededFn(ctx)
	}
}
