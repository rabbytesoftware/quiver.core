package deps

import (
	"context"
	"fmt"
<<<<<<< HEAD
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation"
=======
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/kin"
>>>>>>> 0bde1c23
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Deps interface {
<<<<<<< HEAD
	installation.Installation
	Needing
	Leaving

=======
	MarkWanted(
		ctx context.Context,
		ns domain.Namespace,
	) error
	Finish(
		ctx context.Context,
		job downloadjob.Job,
	) error
	PlanInstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (target domain.Available, needed bool, err error)
	PrepareOrders(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domainRuntime.RunOrder, error)
	OrdersOf(
		ctx context.Context,
		job downloadjob.Job,
		diff models.DepDiff,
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
>>>>>>> 0bde1c23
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
	RetireNeedsOf(
		ctx context.Context,
		gone domain.Namespace,
	) error
}

type deps struct {
	installation.Installation
	Services

	arrow       Arrow
	runtime     Runtime
<<<<<<< HEAD
	graph       Graph
	withdraw    WithdrawFn
	updateEnded func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	)
	leaving sync.Mutex
=======
	plans       kin.Plans
	needs       kin.Needs
	family      Family
	updateEnded func(ctx context.Context, rt domainRuntime.ArrowRuntime)
>>>>>>> 0bde1c23
}

func New(
	arrow Arrow,
	runtime Runtime,
<<<<<<< HEAD
	graph Graph,
	brackets installation.Brackets,
	entrance installation.Entrance,
	services Services,
	withdraw WithdrawFn,
	updateEnded func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
	),
) Deps {
	return &deps{
		Installation: installation.New(arrow, runtime, graph, brackets, entrance),
		Services:     services,
		arrow:        arrow,
		runtime:      runtime,
		graph:        graph,
		withdraw:     withdraw,
		updateEnded:  updateEnded,
	}
}

=======
	services Services,
	family Family,
	updateEnded func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) Deps {
	return &deps{
		installPlanner: &installPlanner{
			installOrders: &installOrders{arrow: arrow, runtime: runtime, plans: family.Plans},
			family:        family,
		},
		installAwaiter: &installAwaiter{runtime: runtime},
		Services:       services,
		arrow:          arrow,
		runtime:        runtime,
		plans:          family.Plans,
		needs:          family.Needs,
		family:         family,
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
	return d.family.Removal.RemoveWithParent(ctx, ns, mayGo, leave)
}

func (d *deps) Finish(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return d.family.Keeping.MarkParent(ctx, job.Namespace)
}

func (d *deps) requireLeaving(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	dependents, needed, err := d.dependentsBeside(ctx, ns)
	if err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	if needed {
		return fmt.Errorf("uninstall: %w", apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, dependents))
	}
	order := domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodUninstall, Variables: vars}
	if err := d.runtime.Prepare(ctx, order); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	return nil
}

func (d *deps) dependentsBeside(
	ctx context.Context,
	ns domain.Namespace,
) (others []domain.Namespace, needed bool, err error) {
	needed, err = d.needs.HasDependents(ctx, ns, "")
	if err != nil || !needed {
		return nil, false, err
	}
	dependents, err := d.needs.GetDependents(ctx, ns)
	if err != nil {
		return nil, false, fmt.Errorf("name dependents: %w", err)
	}
	extensions, err := d.needs.ExtensionsOf(ctx, ns)
	if err != nil {
		return nil, false, fmt.Errorf("name extensions: %w", err)
	}
	goesToo := func(dependent domain.Namespace) bool { return slices.Contains(extensions, dependent) }
	others = slices.DeleteFunc(slices.Clone(dependents), goesToo)
	return others, len(others) > 0 || len(dependents) == 0, nil
}

>>>>>>> 0bde1c23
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
