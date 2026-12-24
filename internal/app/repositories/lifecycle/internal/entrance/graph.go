package entrance

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	Declared(
		arrow *domain.Arrow,
	) []domain.Namespace
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
}
