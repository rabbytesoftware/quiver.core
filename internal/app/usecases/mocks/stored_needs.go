package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockStoredNeeds struct {
	StoredNeedsFn func(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}

func (m *MockStoredNeeds) StoredNeeds(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	if m.StoredNeedsFn != nil {
		return m.StoredNeedsFn(ctx, ns)
	}
	return nil, nil
}
