package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockGraph) Services(
	_ context.Context,
	_ domain.Namespace,
) ([]domain.Namespace, error) {
	return nil, nil
}

func (m *MockGraph) ServiceDependents(
	_ context.Context,
	_ domain.Namespace,
) ([]domain.Namespace, error) {
	return nil, nil
}
