package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	ServiceGraph
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	GetVersionDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	DiffDeps(
		current *domain.Arrow,
		next *domain.Arrow,
	) models.DepDiff
	Declared(
		arrow *domain.Arrow,
	) []domain.Namespace
}
