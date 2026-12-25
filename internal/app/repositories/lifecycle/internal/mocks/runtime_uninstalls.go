package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type MockRuntimeUninstalls struct {
	AwaitUninstalledFn func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func (m *MockRuntimeUninstalls) AwaitUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if m.AwaitUninstalledFn != nil {
		return m.AwaitUninstalledFn(ctx, ns)
	}
	return nil
}
