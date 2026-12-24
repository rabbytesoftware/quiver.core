package extension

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
	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
	MarkUserInstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
