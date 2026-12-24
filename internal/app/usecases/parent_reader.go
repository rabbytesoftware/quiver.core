package usecases

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ParentReader interface {
	WithParents(
		ctx context.Context,
		arrows []models.ArrowListDTO,
	) ([]models.ArrowListDTO, error)
	ParentOf(
		ctx context.Context,
		ns domain.Namespace,
		state domain.ArrowState,
	) (domain.Namespace, error)
}
