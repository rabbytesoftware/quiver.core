package keepfolder

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

type Catalog interface {
	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
}
