package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	Exists(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	ListRows(
		ctx context.Context,
	) ([]domain.Namespace, error)
	FetchVersion(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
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
	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
