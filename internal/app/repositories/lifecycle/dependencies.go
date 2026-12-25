package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/graph.go
type Graph interface {
	installation.Graph

=======
type Dependencies interface {
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)
	HasDependents(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)
>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/dependencies.go
	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
<<<<<<< HEAD:internal/app/repositories/lifecycle/internal/deps/graph.go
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
=======
>>>>>>> 0bde1c23:internal/app/repositories/lifecycle/dependencies.go
}
