package deps

import (
	"context"
	"fmt"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Deps interface {
	MarkWanted(
		ctx context.Context,
		ns domain.Namespace,
	) error
	PlanInstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (target domain.Available, needed bool, err error)
	Orders(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domainRuntime.RunOrder, error)
	OrdersOf(
		ctx context.Context,
		job downloadjob.Job,
		declared []domain.Namespace,
	) ([]domainRuntime.RunOrder, error)
	Judge(
		ctx context.Context,
		job downloadjob.Job,
	) (target domain.Available, moved bool, err error)
	Refresh(
		ctx context.Context,
		job downloadjob.Job,
	) error
	CarryOut(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Uninstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) error
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Stop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	StopIfRunning(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Dependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	VersionDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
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
}

type deps struct {
	*installPlanner
	*installAwaiter
	Services

	arrow       Arrow
	runtime     Runtime
	graph       Graph
	withdraw    WithdrawFn
	updateEnded func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)
	leaving sync.Mutex
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	brackets Brackets,
	services Services,
	withdraw WithdrawFn,
	updateEnded func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) Deps {
	return &deps{
		installPlanner: &installPlanner{
			installOrders: &installOrders{arrow: arrow, runtime: runtime, graph: graph},
			brackets:      brackets,
		},
		installAwaiter: &installAwaiter{runtime: runtime},
		Services:       services,
		arrow:          arrow,
		runtime:        runtime,
		graph:          graph,
		withdraw:       withdraw,
		updateEnded:    updateEnded,
	}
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
	if state != domain.ArrowStateRunning {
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
	if ended.State == domain.ArrowStateRunning {
		return apperrors.NewStateViolation("stop", string(ended.State))
	}
	return nil
}
