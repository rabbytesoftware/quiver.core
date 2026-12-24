package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Deps interface {
	HasInstalledDependent(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	TakeUnneeded(
		ctx context.Context,
		ns domain.Namespace,
	)
	VersionDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	OrdersOf(
		ctx context.Context,
		job downloadjob.Job,
		declared []domain.Namespace,
	) ([]domainRuntime.RunOrder, error)
	InstallAdded(
		ctx context.Context,
		job downloadjob.Job,
		added []domain.Namespace,
	) error
	RunAwaited(
		ctx context.Context,
		order domainRuntime.RunOrder,
		begin func(
			ctx context.Context,
			order domainRuntime.RunOrder,
		) error,
	) error
}
