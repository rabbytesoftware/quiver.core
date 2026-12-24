package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockGraph) Declared(
	_ *domain.Arrow,
) []domain.Namespace {
	return nil
}

func (m *MockGraph) VersionDependents(
	_ context.Context,
	_ domain.Namespace,
) ([]domain.Namespace, error) {
	return nil, nil
}
