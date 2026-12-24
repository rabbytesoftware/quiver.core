package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Renaming interface {
	Rename(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
		release models.Release,
	) error
	FinishRenames(
		ctx context.Context,
		hold func(
			ctx context.Context,
			names ...domain.Namespace,
		) (letGo func(), err error),
	)
}
