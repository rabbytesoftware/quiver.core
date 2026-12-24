package deps

import (
	"context"
	"fmt"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Deps interface {
	Install(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (bool, error)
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
		ns domain.Namespace,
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
	arrow       Arrow
	runtime     Runtime
	graph       Graph
	brackets    Brackets
	updateEnded func(ctx context.Context, rt domainRuntime.ArrowRuntime)
	deciding    sync.Mutex
	held        map[domain.Namespace]int
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	brackets Brackets,
	updateEnded func(ctx context.Context, rt domainRuntime.ArrowRuntime),
) Deps {
	return &deps{
		arrow:       arrow,
		runtime:     runtime,
		graph:       graph,
		brackets:    brackets,
		updateEnded: updateEnded,
		held:        make(map[domain.Namespace]int),
	}
}

func (d *deps) Install(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (bool, error) {
	ns, err := d.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("install: %w", err)
	}

	exists, err := d.arrow.Exists(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("install: %w", err)
	}
	if !exists {
		return false, fmt.Errorf("install: %w", apperrors.ErrNotFound)
	}

	if err := d.arrow.MarkUserInstalled(ctx, ns); err != nil {
		return false, fmt.Errorf("install: %w", err)
	}

	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("install: get state: %w", err)
	}
	if !needsInstall(state) {
		return false, d.installDeps(ctx, ns)
	}

	closeBracket, err := d.brackets.Open(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("install: %w", err)
	}
	defer closeBracket()
	if err := d.advanceToAvailable(ctx, ns); err != nil {
		return false, fmt.Errorf("install: %w", err)
	}
	if err := d.installDeps(ctx, ns); err != nil {
		return false, err
	}
	began, err := d.beginInstallHeld(ctx, ns, vars)
	if err != nil {
		return false, fmt.Errorf("install: %w", err)
	}
	return began, nil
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

	hasDeps, err := d.graph.HasDependents(ctx, ns, "")
	if err != nil {
		return err
	}
	if hasDeps {
		return d.refuseUninstall(ctx, ns)
	}
	return d.runtime.BeginUninstall(ctx, ns, vars)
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
