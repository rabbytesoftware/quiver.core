package extension

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Found struct {
	Hits      []models.CatalogHit
	Rows      []vault.IndexRow
	Installed []domain.Namespace
}

func (f Found) IsInstalled(
	ns domain.Namespace,
) bool {
	return slices.Contains(f.Installed, ns)
}
