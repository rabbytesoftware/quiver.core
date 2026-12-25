package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockArrow) ListRepository(
	_ context.Context,
	_ domain.Namespace,
) ([]domain.Arrow, error) {
	return []domain.Arrow{}, nil
}
