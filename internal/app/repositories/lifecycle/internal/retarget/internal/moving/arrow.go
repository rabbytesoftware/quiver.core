package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ListRows(
		ctx context.Context,
	) ([]domain.Namespace, error)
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
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
