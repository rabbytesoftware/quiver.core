package bracket

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	DiffDeps(
		before *domain.Arrow,
		after *domain.Arrow,
	) models.DepDiff
}
