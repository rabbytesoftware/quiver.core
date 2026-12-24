package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockGraph) Services(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.ServicesFn != nil {
		return m.ServicesFn(ctx, ns)
	}
	return nil, nil
}

func (m *MockGraph) ServiceDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.ServiceDependentsFn != nil {
		return m.ServiceDependentsFn(ctx, ns)
	}
	return nil, nil
}
