package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockNewestAccepted struct {
	NewestAcceptedFn func(
		ctx context.Context,
		ns domain.Namespace,
		accepts func(extension domain.Arrow) bool,
	) (*domain.Arrow, error)
}

func (m *MockNewestAccepted) NewestAccepted(
	ctx context.Context,
	ns domain.Namespace,
	accepts func(extension domain.Arrow) bool,
) (*domain.Arrow, error) {
	if m.NewestAcceptedFn == nil {
		return nil, nil
	}
	return m.NewestAcceptedFn(ctx, ns, accepts)
}
