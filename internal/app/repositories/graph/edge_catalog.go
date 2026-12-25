package graph

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

type EdgeCatalog interface {
	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
}
