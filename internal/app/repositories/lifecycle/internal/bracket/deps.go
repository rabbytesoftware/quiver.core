package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Deps interface {
	StopIfRunning(
		ctx context.Context,
		ns domain.Namespace,
	) error
	SyncTargetDeps(
		ctx context.Context,
		ns domain.Namespace,
		current *domain.Arrow,
		target *domain.Arrow,
	) error
}
