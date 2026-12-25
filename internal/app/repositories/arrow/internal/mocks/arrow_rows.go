package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockCQRS) ListRows(
	ctx context.Context,
) ([]domain.Namespace, error) {
	if m.ListRowsFn != nil {
		return m.ListRowsFn(ctx)
	}
	return []domain.Namespace{}, nil
}
