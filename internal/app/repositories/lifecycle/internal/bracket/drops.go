package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Drops interface {
	Mark(
		ctx context.Context,
		lost []domain.Namespace,
		target domain.Arrow,
	) (dropped []domain.Namespace, err error)
	Yield(
		ctx context.Context,
		dropped []domain.Namespace,
		gained []domain.Namespace,
	) error
	Return(
		ctx context.Context,
		target domain.Arrow,
	) error
}
