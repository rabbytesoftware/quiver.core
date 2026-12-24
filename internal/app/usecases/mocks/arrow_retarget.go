package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockArrow) Retarget(
	_ context.Context,
	_ domain.Namespace,
	_ domain.Namespace,
	_ domain.Available,
) error {
	return nil
}
