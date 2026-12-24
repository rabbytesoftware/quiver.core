package deps

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/joining"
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
	Stop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	StopIfRunning(
		ctx context.Context,
		ns domain.Namespace,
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
	extensions  Extensions
	withdraw    func(ctx context.Context, ns domain.Namespace) error
	updateEnded func(ctx context.Context, rt domainRuntime.ArrowRuntime)
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	brackets Brackets,
	services Services,
	extensions Extensions,
	withdraw func(ctx context.Context, ns domain.Namespace) error,
	updateEnded func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) Deps {
	waits := func(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error) {
		return stateIs(ctx, runtime, ns, needsFiles)
	}
	return &deps{
		installPlanner: &installPlanner{
			installOrders: &installOrders{arrow: arrow, runtime: runtime, graph: graph, joining: joining.New(arrow, brackets, extensions, waits)},
			brackets:      brackets,
			extensions:    extensions,
		},
		installAwaiter: &installAwaiter{runtime: runtime},
		Services:       services,
		arrow:          arrow,
		runtime:        runtime,
		graph:          graph,
		extensions:     extensions,
		withdraw:       withdraw,
		updateEnded:    updateEnded,
	}
}

func (d *deps) Uninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	ns, err := d.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	mayGo := func(ctx context.Context) error { return d.requireLeaving(ctx, ns, vars) }
	leave := func(ctx context.Context) error { return d.runtime.BeginUninstall(ctx, ns, vars) }
	return d.extensions.RemoveWithParent(ctx, ns, mayGo, leave)
}

func (d *deps) requireLeaving(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	needed, err := d.graph.HasDependents(ctx, ns, "")
	if err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	if needed {
		return d.refuseUninstall(ctx, ns)
	}
	order := domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodUninstall, Variables: vars}
	if err := d.runtime.Prepare(ctx, order); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	return nil
}

func (d *deps) refuseUninstall(
	ctx context.Context,
	ns domain.Namespace,
) error {
	dependents, err := d.graph.GetDependents(ctx, ns)
	if err != nil {
		return fmt.Errorf("uninstall: name dependents: %w", err)
	}
	return fmt.Errorf("uninstall: %w", apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, dependents))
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
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
