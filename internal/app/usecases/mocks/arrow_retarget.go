package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockArrow) Retarget(
	_ context.Context,
	_ domain.Namespace,
	_ domain.Namespace,
	_ models.Release,
) error {
	return nil
}
