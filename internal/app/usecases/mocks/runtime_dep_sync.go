package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (m *MockRuntime) SettleDepSync(
	_ context.Context,
	_ domain.Namespace,
	_ domainRuntime.DepSyncInfo,
) error {
	return nil
}
