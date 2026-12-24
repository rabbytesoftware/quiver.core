package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockParentVersions struct {
	ParentVersionsFn func(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
}

func (m *MockParentVersions) ParentVersions(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Arrow, error) {
	if m.ParentVersionsFn == nil {
		return nil, nil
	}
	return m.ParentVersionsFn(ctx, parent)
}
