package store

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rows interface {
	ListRepository(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
}

func (r *storeService) ListRepository(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	rows, err := r.db.FindRepository(ctx, ns.GetQUID())
	if err != nil {
		return nil, fmt.Errorf("reader list repository: %w", err)
	}
	return rows, nil
}
