package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Library interface {
	Search(
		ctx context.Context,
		q models.SearchQuery,
	) ([]models.CatalogHit, error)
	Versions(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
	ParentVersions(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
	HeldManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, bool)
}
