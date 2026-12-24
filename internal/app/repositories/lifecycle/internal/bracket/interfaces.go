package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Arrow interface {
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	CheckAvailable(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Available, error)
	ManifestAt(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
	TargetUnmoved(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (bool, error)
	RefreshToTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
	Advance(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
}

type Runtime interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
	Prepare(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	BeginExecution(
		ctx context.Context,
		ns domain.Namespace,
		method string,
		vars map[string]string,
	) error
	BeginUpdate(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error
	Forget(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type Graph interface {
	DiffDeps(
		old, new *domain.Arrow,
	) models.DepDiff
}

type Settler interface {
	Settling(ns domain.Namespace) bool
	Outcome(
		ns domain.Namespace,
	) (<-chan error, func())
	RestoreAbandoned(
		ctx context.Context,
		ns domain.Namespace,
	)
}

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
