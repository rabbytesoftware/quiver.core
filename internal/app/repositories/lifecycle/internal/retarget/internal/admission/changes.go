package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Changes interface {
	Compare(
		ctx context.Context,
		pending domainRuntime.DepSyncInfo,
		current *domain.Arrow,
		target *domain.Arrow,
	) (added, retired []domain.Namespace, err error)
}
