package cataloguing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Renaming interface {
	Retarget(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
		release models.Release,
	) error
	ReleaseName(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
