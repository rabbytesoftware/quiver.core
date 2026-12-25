package store

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type NewRows interface {
	ResolveNew(
		ctx context.Context,
		ns domain.Namespace,
		exists func(
			ctx context.Context,
			ns domain.Namespace,
		) (bool, error),
	) (identity domain.Namespace, arrow *domain.Arrow, err error)
}
