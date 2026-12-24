package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Deps interface {
	StopIfRunning(
		ctx context.Context,
		ns domain.Namespace,
	) error
	OrdersOf(
		ctx context.Context,
		job downloadjob.Job,
		declared []domain.Namespace,
	) ([]domainRuntime.RunOrder, error)
	SyncTargetDeps(
		ctx context.Context,
		job downloadjob.Job,
		current *domain.Arrow,
		target *domain.Arrow,
	) error
}
