package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
	StoredNeeds(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	HasDependents(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)
	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	DiffDeps(
		before *domain.Arrow,
		after *domain.Arrow,
	) models.DepDiff
}
