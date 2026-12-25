package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) OnRuntimeEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if rt.State == domain.ArrowStateRunning {
		return
	}
	d.StopUnneeded(ctx)
	if rt.LastReturn == nil {
		return
	}
	switch rt.LastReturn.Method {
	case domain.MethodStop:
		d.onStopEnded(ctx, rt)
	case domain.MethodUninstall:
		d.onUninstallEnded(ctx, rt)
	case domain.MethodUpdate:
		d.updateEnded(ctx, rt)
	}
}

func (d *deps) onStopEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if err := d.take(ctx, rt.Ref, d.cascadeBesides(rt.Ref).uninstall); err != nil {
		slog.WarnContext(ctx, "retire a dependency that has stopped", "ns", rt.Ref, "err", err)
	}
}

func (d *deps) onUninstallEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if !rt.LastReturn.Succeeded() {
		return
	}
	if err := d.retireNeeds(ctx, rt); err != nil {
		slog.InfoContext(ctx, "retire what an arrow needed: looked at again at the next start", "ns", rt.Ref, "err", err)
		return
	}
	if err := d.runtime.TakeNeeds(ctx, rt.Ref); err != nil {
		slog.WarnContext(ctx, "retire what an arrow needed: looked at again at the next start", "ns", rt.Ref, "err", err)
	}
}

func (d *deps) RetireNeedsOf(
	ctx context.Context,
	gone domain.Namespace,
) error {
	rt, err := d.runtime.GetRuntime(ctx, gone)
	if err != nil {
		return fmt.Errorf("what %s left: %w", gone, err)
	}
	return d.retireNeeds(ctx, domainRuntime.ArrowRuntime{Ref: gone, PendingDepSync: new(rt.PendingDeps())})
}

func (d *deps) retireNeeds(
	ctx context.Context,
	gone domainRuntime.ArrowRuntime,
) error {
	plan, err := d.graph.Resolve(ctx, gone.Ref)
	if err != nil {
		return fmt.Errorf("what %s needed: %w", gone.Ref, err)
	}
	dependencies := gone.PendingDeps().All()
	for _, entry := range plan {
		dependencies = append(dependencies, entry.Namespace)
	}
	cascade := d.cascadeBesides(gone.Ref)
	left := make([]error, 0, len(dependencies))
	for _, name := range joined(dependencies) {
		left = append(left, d.take(ctx, name, cascade.removeForGood))
	}
	return errors.Join(left...)
}

func (d *deps) take(
	ctx context.Context,
	declared domain.Namespace,
	step func(
		ctx context.Context,
		row domain.Namespace,
	) error,
) error {
	row, err := d.arrow.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find %s in the catalog: %w", declared, err)
	}
	if err := step(ctx, row); err != nil {
		return fmt.Errorf("take %s away: %w", row, err)
	}
	return nil
}

func (d *deps) cascadeBesides(
	ended domain.Namespace,
) *unneeded {
	return &unneeded{
		arrow:    d.arrow,
		runtime:  d.runtime,
		keepers:  &keepers{arrow: d.arrow, runtime: d.runtime},
		withdraw: d.withdraw,
		besides:  ended,
		isNeeded: func(ctx context.Context, row domain.Namespace) (bool, error) {
			return d.hasInstalledDependent(ctx, ended, row)
		},
	}
}

func (d *deps) HasInstalledDependent(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	return d.hasInstalledDependent(ctx, ns, ns)
}

func (d *deps) TakeUnneeded(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := d.take(ctx, ns, d.cascadeBesides(ns).remove); err != nil {
		slog.WarnContext(ctx, "cascade: a dependency stays as it is", "ns", ns, "err", err)
	}
}

func (d *deps) hasInstalledDependent(
	ctx context.Context,
	ended domain.Namespace,
	row domain.Namespace,
) (bool, error) {
	dependents, err := d.graph.GetDependents(ctx, row)
	if err != nil {
		return false, fmt.Errorf("read dependents: %w", err)
	}
	for _, dependent := range dependents {
		if dependent == ended {
			continue
		}
		state, err := d.runtime.GetState(ctx, dependent)
		if err != nil {
			return false, fmt.Errorf("get state of %s: %w", dependent, err)
		}
		if isPresent(state) {
			return true, nil
		}
	}
	return false, nil
}

func isPresent(
	state domain.ArrowState,
) bool {
	return state != "" && state != domain.ArrowStateAbsent && state != domain.ArrowStateRemoved
}
