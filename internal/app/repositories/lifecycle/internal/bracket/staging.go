package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (u *updater) stage(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	target manifest.Fetched,
) (*domain.Arrow, error) {
	diff := u.graph.DiffDeps(current, target.Arrow)
	dropped, err := u.drops.Mark(ctx, diff.Lost(), *target.Arrow)
	if err != nil {
		return nil, err
	}
	staged, err := u.arrow.StageTarget(ctx, ns, target)
	if err != nil {
		return nil, err
	}
	return staged, u.drops.Yield(ctx, dropped, diff.Gained())
}
