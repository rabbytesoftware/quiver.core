package assemblerinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type GetArrowFn func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error)

func (f GetArrowFn) ManifestOf(
	ctx context.Context,
	order domainRuntime.RunOrder,
) (*domain.Arrow, error) {
	if order.Manifest != nil {
		return order.Manifest, nil
	}
	return f(ctx, order.Namespace)
}
