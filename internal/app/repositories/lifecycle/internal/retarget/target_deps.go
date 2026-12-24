package retarget

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type TargetDeps interface {
	moving.Deps

	Compare(
		pending domainRuntime.DepSyncInfo,
		current *domain.Arrow,
		target *domain.Arrow,
	) (added, retired []domain.Namespace, err error)
}
