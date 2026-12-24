package cataloguing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Store interface {
	ResolveNew(
		ctx context.Context,
		ns domain.Namespace,
		exists func(
			ctx context.Context,
			ns domain.Namespace,
		) (bool, error),
	) (identity domain.Namespace, arrow *domain.Arrow, err error)
	CacheRelease(
		ctx context.Context,
		identity domain.Namespace,
		release domain.Available,
	) error
}
