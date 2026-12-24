package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func (m *MockArrow) MeasureUsage(
	_ context.Context,
	_ domain.Namespace,
) (diskusage.Usage, error) {
	return diskusage.Usage{}, nil
}

func (m *MockArrow) RecordUsage(
	_ context.Context,
	_ domain.Namespace,
	_ diskusage.Usage,
) error {
	return nil
}
