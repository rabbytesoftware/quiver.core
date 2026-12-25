package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockGraph) GetVersionDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.GetVersionDependentsFn != nil {
		return m.GetVersionDependentsFn(ctx, ns)
	}
	return nil, nil
}
