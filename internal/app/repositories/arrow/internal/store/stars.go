package store

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Stars interface {
	KnownStars(
		ctx context.Context,
		ns domain.Namespace,
	) (stars *int, checkedAt time.Time)
}

func (r *storeService) KnownStars(
	ctx context.Context,
	ns domain.Namespace,
) (stars *int, checkedAt time.Time) {
	rows, err := r.ListRepository(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "store: rows whose stars are known", "ns", ns, "err", err)
	}
	latest := latestChecked(rows)
	if latest.Stars != nil {
		return latest.Stars, latest.StarsCheckedAt
	}
	return r.foundStars(ctx, ns), latest.StarsCheckedAt
}

func (r *storeService) foundStars(
	ctx context.Context,
	ns domain.Namespace,
) *int {
	if r.vault == nil {
		return nil
	}
	stars, err := r.vault.FindStars(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "store: stars a search found", "ns", ns, "err", err)
		return nil
	}
	return stars
}

func latestChecked(
	rows []domain.Arrow,
) domain.Arrow {
	if len(rows) == 0 {
		return domain.Arrow{}
	}
	return slices.MaxFunc(rows, func(
		a domain.Arrow,
		b domain.Arrow,
	) int {
		return a.StarsCheckedAt.Compare(b.StarsCheckedAt)
	})
}
