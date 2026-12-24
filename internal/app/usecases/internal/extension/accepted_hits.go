package extension

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func AcceptedHits(
	parents []domain.Arrow,
	hits []models.CatalogHit,
) []models.CatalogHit {
	return slices.DeleteFunc(slices.Clone(hits), func(hit models.CatalogHit) bool {
		return !isAccepted(parents, hit.Metadata)
	})
}
