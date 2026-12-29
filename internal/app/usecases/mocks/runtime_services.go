package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockRuntime) Methods(
	_ domain.Arrow,
) []domain.MethodEntry {
	return nil
}

func (m *MockRuntime) StopRenewal(
	ctx context.Context,
) error {
	if m.StopRenewalFn != nil {
		return m.StopRenewalFn(ctx)
	}
	return nil
}
