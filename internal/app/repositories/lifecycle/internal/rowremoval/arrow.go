package rowremoval

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
