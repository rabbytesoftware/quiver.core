package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockArrow) RecordApp(
	_ context.Context,
	_ domain.Namespace,
	_ *bool,
) error {
	return nil
}
