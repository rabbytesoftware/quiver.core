package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockRemnant struct {
	RequireEndedFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockRemnant) RequireEnded(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.RequireEndedFn != nil {
		return m.RequireEndedFn(ctx, ns)
	}
	return nil
}
