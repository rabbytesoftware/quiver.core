package advance

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Releases interface {
	NewestAccepted(
		ctx context.Context,
		identity domain.Namespace,
		kind domain.SelectorKind,
		check func(
			ctx context.Context,
			arrow *domain.Arrow,
		) (bool, error),
	) (*domain.Arrow, error)
	NewerAccepted(
		ctx context.Context,
		current domain.Arrow,
		ahead domain.Available,
		check func(
			ctx context.Context,
			arrow *domain.Arrow,
		) (bool, error),
	) (*domain.Arrow, error)
	CacheRelease(
		ctx context.Context,
		identity domain.Namespace,
		release domain.Available,
	) error
}
