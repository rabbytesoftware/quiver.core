package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockRemnant struct {
	RequireFreeFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockRemnant) RequireFree(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.RequireFreeFn != nil {
		return m.RequireFreeFn(ctx, ns)
	}
	return nil
}
