package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockRuntime) JobRuns(
	_ context.Context,
	_ string,
) (living, unread []domain.Namespace, err error) {
	return nil, nil, nil
}
