package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Runtime interface {
	moving.Runtime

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
	LookForApps(
		ctx context.Context,
	)
	LeaveApps(
		ctx context.Context,
		names ...domain.Namespace,
	) (letBack func())
	IsAtRest(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	AwaitRest(
		ctx context.Context,
		ns domain.Namespace,
	) error
	EndRuns(
		ctx context.Context,
		jobID string,
	) error
	ReconcileVersionBadge(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
