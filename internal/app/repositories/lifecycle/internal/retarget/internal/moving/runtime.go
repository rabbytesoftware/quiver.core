package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Runtime interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	RenameOutput(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	Inherit(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	SettleDepSync(
		ctx context.Context,
		ns domain.Namespace,
		pending domainRuntime.DepSyncInfo,
	) error
}
