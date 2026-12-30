package deps

import (
	"context"
	"fmt"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parent"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

// Deps runs the verbs that walk a row's dependencies and the cascades that
// follow a runtime's end.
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
	// StopIfRunning stops ns and waits for the stop to finish before
	// returning, so an update never races a still-running execution. A no-op
	// for any state other than Running.
	StopIfRunning(
		ctx context.Context,
		ns domain.Namespace,
	) error
	// SyncTargetDeps lands the dependencies the target manifest gained or
	// lost as pending on the row, then syncs whatever is pending.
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
}

type deps struct {
	arrow       Arrow
	runtime     Runtime
	graph       Graph
	brackets    Brackets
	parents     parent.Parents
	updateEnded func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
		committed func(ctx context.Context),
	)
	removed sync.Map
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	brackets Brackets,
	parents parent.Parents,
	updateEnded func(
		ctx context.Context,
		rt domainRuntime.ArrowRuntime,
		committed func(ctx context.Context),
	),
) Deps {
	return &deps{
		arrow:       arrow,
		runtime:     runtime,
		graph:       graph,
		brackets:    brackets,
		parents:     parents,
		updateEnded: updateEnded,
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
	if err := d.parents.Place(ctx, ns); err != nil {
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

	row, err := d.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("uninstall: get state: %w", err)
	}
	if state := row.StateAtRest(); state != domain.ArrowStateReady && state != domain.ArrowStateOutdated {
		return d.uninstallHeld(ctx, ns, vars)
	}
	if err := d.uninstallExtensions(ctx, ns); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	closeBracket, err := d.brackets.Open(ctx, ns)
	if err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	defer closeBracket()
	return d.uninstallHeld(ctx, ns, vars)
}

func (d *deps) uninstallHeld(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	hasDeps, err := d.graph.HasDependents(ctx, ns, "")
	if err != nil {
		return err
	}
	if hasDeps {
		return d.refuseUninstall(ctx, ns)
	}
	return d.runtime.BeginUninstall(ctx, ns, vars)
}

func (d *deps) uninstallExtensions(
	ctx context.Context,
	parent domain.Namespace,
) error {
	extensions, err := d.graph.ExtensionsOf(ctx, parent)
	if err != nil {
		return err
	}
	dependents, err := d.graph.GetDependents(ctx, parent)
	if err != nil {
		return fmt.Errorf("name dependents: %w", err)
	}
	if len(dependents) > len(extensions) {
		return nil
	}
	for i, extension := range extensions {
		if err := d.uninstallAndWait(ctx, extension); err != nil {
			_, reason, _ := apperrors.Describe(err)
			stayed := apperrors.NewAffectedArrows(apperrors.ErrExtensionRemovalFailed, extensions[i:i+1])
			return fmt.Errorf("%w: %w", stayed.With("removed", extensions[:i]).With("message", reason), err)
		}
	}
	return nil
}

func (d *deps) uninstallAndWait(
	ctx context.Context,
	extension domain.Namespace,
) error {
	state, err := d.runtime.GetState(ctx, extension)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state.IsGone() {
		return d.parents.Release(ctx, extension)
	}
	isNeeded, err := d.graph.HasDependents(ctx, extension, "")
	if err != nil {
		return err
	}
	if isNeeded {
		return d.refuseUninstall(ctx, extension)
	}
	if err := d.StopIfRunning(ctx, extension); err != nil {
		return err
	}
	ended, err := d.runToEnd(ctx, extension, func() error { return d.Uninstall(ctx, extension, nil) })
	if err != nil {
		return err
	}
	if !ended.State.IsGone() {
		return apperrors.NewStateViolation("uninstall", string(ended.State))
	}
	return d.parents.Release(ctx, extension)
}

func (d *deps) runToEnd(
	ctx context.Context,
	ns domain.Namespace,
	begin func() error,
) (domainRuntime.ArrowRuntime, error) {
	ended, unsubscribe, err := d.runtime.ListenEnded(ctx, ns)
	if err != nil {
		return domainRuntime.ArrowRuntime{}, fmt.Errorf("listen: %w", err)
	}
	defer unsubscribe()
	if err := begin(); err != nil {
		return domainRuntime.ArrowRuntime{}, err
	}
	select {
	case rt := <-ended:
		return rt, nil
	case <-ctx.Done():
		return domainRuntime.ArrowRuntime{}, ctx.Err()
	}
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

func refuseIfRunning(
	ended domainRuntime.ArrowRuntime,
) error {
	if ended.State != domain.ArrowStateRunning {
		return nil
	}
	return apperrors.NewStateViolation("update", string(ended.State))
}

func (d *deps) StopIfRunning(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row, err := d.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if row.StateAtRest() != domain.ArrowStateRunning {
		return nil
	}

	ended, err := d.runToEnd(ctx, ns, func() error { return d.runtime.BeginStop(ctx, ns) })
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	return refuseIfRunning(ended)
}
