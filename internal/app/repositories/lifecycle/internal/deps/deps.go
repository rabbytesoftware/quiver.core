package deps

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Deps interface {
	installation.Installation

	Finish(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Uninstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	Stop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	StopIfRunning(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Compare(
		ctx context.Context,
		pending domainRuntime.DepSyncInfo,
		current *domain.Arrow,
		target *domain.Arrow,
	) (added, retired []domain.Namespace, err error)
	OrdersToUpdate(
		ctx context.Context,
		job downloadjob.Job,
		current *domain.Arrow,
		target *domain.Arrow,
	) ([]domainRuntime.RunOrder, error)
	SyncTargetDeps(
		ctx context.Context,
		job downloadjob.Job,
		current *domain.Arrow,
		target *domain.Arrow,
	) error
	OnRuntimeEnded(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)
	Methods(
		ctx context.Context,
		arrow domain.Arrow,
	) ([]domain.MethodEntry, error)
	RunWithServices(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	StopUnneeded(
		ctx context.Context,
	)
	RetireNeedsOf(
		ctx context.Context,
		gone domain.Namespace,
	) error
	TakeUnneeded(
		ctx context.Context,
		ns domain.Namespace,
	)
}

type deps struct {
	installation.Installation
	Services

	arrow       Arrow
	runtime     Runtime
	graph       Graph
	family      Family
	updateEnded func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	open func(
		ctx context.Context,
		ns domain.Namespace,
	) (done func(), err error),
	entrance installation.Entrance,
	services Services,
	family Family,
	updateEnded func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) Deps {
	return &deps{
		Installation: installation.New(arrow, runtime, graph, open, entrance, family.Placing, family.Dropping),
		Services:     services,
		arrow:        arrow,
		runtime:      runtime,
		graph:        graph,
		family:       family,
		updateEnded:  updateEnded,
	}
}

func (d *deps) Finish(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return d.family.Keeping.MarkParent(ctx, job.Namespace)
}

func (d *deps) Stop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	ns, err := d.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}

	return d.runtime.BeginStop(ctx, ns)
}

func (d *deps) StopIfRunning(
	ctx context.Context,
	ns domain.Namespace,
) error {
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if !isGoingOn(state) {
		return nil
	}

	ch, unsub, err := d.runtime.ListenEnded(ctx, ns)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer unsub()

	if err := d.runtime.BeginStop(ctx, ns); err != nil {
		return fmt.Errorf("begin stop: %w", err)
	}

	select {
	case ended := <-ch:
		return requireStopped(ended)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func requireStopped(
	ended domainRuntime.ArrowRuntime,
) error {
	if isGoingOn(ended.State) {
		return apperrors.NewStateViolation("stop", string(ended.State))
	}
	return nil
}

func isGoingOn(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateRunning || state == domain.ArrowStateDetached
}
