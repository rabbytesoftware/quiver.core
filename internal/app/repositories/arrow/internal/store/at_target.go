package store

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (r *storeService) resolveAtTarget(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	if r.manifold == nil {
		return nil, false
	}
	_, arrow, err := r.ResolveInstall(ctx, ns, Preview())
	return arrow, err == nil
}
