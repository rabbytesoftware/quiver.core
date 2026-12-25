package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	Rows

	Retarget(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
		release models.Release,
	) error
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
