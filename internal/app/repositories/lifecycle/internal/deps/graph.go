package deps

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	installation.Graph

	DiffDeps(
		current *domain.Arrow,
		next *domain.Arrow,
	) models.DepDiff
}
