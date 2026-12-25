package store

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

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

func (r *storeService) ListRepository(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	views, err := r.db.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("reader list repository: %w", err)
	}
	var rows []domain.Arrow
	for _, view := range views {
		rows = append(rows, metadataOf(view.Versions)...)
	}
	return slices.DeleteFunc(rows, func(
		row domain.Arrow,
	) bool {
		return row.Namespace.GetQUID() != ns.GetQUID()
	}), nil
}

func metadataOf(
	versions []storage.VersionRef,
) []domain.Arrow {
	rows := make([]domain.Arrow, 0, len(versions))
	for _, version := range versions {
		row := version.Metadata
		row.Namespace = version.Namespace
		rows = append(rows, row)
	}
	return rows
}
