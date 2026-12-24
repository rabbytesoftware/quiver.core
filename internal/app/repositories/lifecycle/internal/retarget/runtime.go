package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Runtime interface {
	LookForApps(
		ctx context.Context,
	)
	GetRuntime(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	Prepare(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	SettlePorts(
		ctx context.Context,
		ns domain.Namespace,
	) error
	BeginUpdate(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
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
	ReconcileVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
