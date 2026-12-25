package cleanup

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

type Library interface {
	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
}
