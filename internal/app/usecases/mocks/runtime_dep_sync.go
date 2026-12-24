package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockRuntime) SettleDepSync(
	_ context.Context,
	_ domain.Namespace,
	_ []domain.Namespace,
) error {
	return nil
}
