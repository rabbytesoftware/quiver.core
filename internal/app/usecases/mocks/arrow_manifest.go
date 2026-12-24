package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockArrow) ManifestAt(
	_ context.Context,
	ns domain.Namespace,
	_ domain.Available,
) (*domain.Arrow, error) {
	return &domain.Arrow{Namespace: ns}, nil
}
