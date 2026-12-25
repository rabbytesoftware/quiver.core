package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type State interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	SettleDepSync(
		ctx context.Context,
		ns domain.Namespace,
		pending domainRuntime.DepSyncInfo,
	) error
}
