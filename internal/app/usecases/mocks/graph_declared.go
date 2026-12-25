package mocks

import "github.com/rabbytesoftware/quiver.core/internal/domain"

func (m *MockGraph) Declared(
	_ *domain.Arrow,
) []domain.Namespace {
	return nil
}
