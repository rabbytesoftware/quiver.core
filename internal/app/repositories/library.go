package repositories

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type library interface {
	List(
		ctx context.Context,
		userInstalled *bool,
	) ([]models.ArrowView, error)
	MarkDropped(
		ctx context.Context,
		ns domain.Namespace,
	) error
	MarkNeeded(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
