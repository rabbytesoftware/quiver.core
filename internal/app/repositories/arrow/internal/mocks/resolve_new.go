package mocks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (m *MockCQRS) ResolveNew(
	ctx context.Context,
	ns domain.Namespace,
	_ func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error),
) (identity domain.Namespace, arrow *domain.Arrow, err error) {
	return m.ResolveInstall(ctx, ns)
}
