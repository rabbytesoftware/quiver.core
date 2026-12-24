package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Library interface {
	Manifests

	Search(
		ctx context.Context,
		q models.SearchQuery,
	) ([]models.CatalogHit, error)
	ParentVersions(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
}
