package keepedge

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Edges interface {
	SyncDependencies(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error
}
