package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockLifecycle) Dependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.DependentsFn != nil {
		return m.DependentsFn(ctx, ns)
	}
	return nil, nil
}
