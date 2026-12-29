package store

import (
	"context"

	"golang.org/x/sync/singleflight"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

type Found interface {
	ResolveFoundManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
}

func (r *storeService) ResolveFoundManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return r.found.ResolveManifest(ctx, ns)
}

func (r *storeService) unattended() *storeService {
	var arrows manifold.ArrowReader
	if r.manifold != nil {
		arrows = r.manifold.Found()
	}
	return &storeService{
		db:              r.db,
		resolveManifest: newResolver(r.vault, arrows, r.onRefreshed),
		onRefreshed:     r.onRefreshed,
		recheckStop:     r.recheckStop,
		stopRechecks:    r.stopRechecks,
		vault:           r.vault,
		manifold:        r.manifold,
		arrows:          arrows,
	}
}

func ownCopy(
	landed singleflight.Result,
) (*domain.Arrow, error) {
	if landed.Err != nil {
		return nil, landed.Err
	}
	arrow := *landed.Val.(*domain.Arrow)
	return &arrow, nil
}
