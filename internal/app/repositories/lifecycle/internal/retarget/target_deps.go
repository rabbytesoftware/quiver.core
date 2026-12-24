package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type TargetDeps interface {
	Compare(
		pending domainRuntime.DepSyncInfo,
		current *domain.Arrow,
		target *domain.Arrow,
	) (added, retired []domain.Namespace, err error)
	Retire(
		ctx context.Context,
		owner domain.Namespace,
		names []domain.Namespace,
		kept []domain.Namespace,
	) ([]domain.Namespace, error)
}
