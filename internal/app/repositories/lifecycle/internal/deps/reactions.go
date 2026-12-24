package deps

import (
	"context"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) OnRuntimeEnded(ctx context.Context, rt domainRuntime.ArrowRuntime) {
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
	plan, err := d.graph.Resolve(ctx, rt.Ref)
	if err != nil {
		return
	}
	for _, entry := range plan {
		if entry.Type == domain.ServiceDep {
			d.stopUnusedService(ctx, rt.Ref, entry.Namespace)
		}
	}
	d.maybeAutoUninstallStopped(ctx, rt.Ref)
}

func (d *deps) stopUnusedService(
	ctx context.Context,
	stopped domain.Namespace,
	declared domain.Namespace,
) {
	row, state, err := d.dependencyRow(ctx, declared)
	if err != nil {
		return
	}
	if state != domain.ArrowStateRunning && state != domain.ArrowStateStopping {
		return
	}
	if d.isUsedBesides(ctx, stopped, row) {
		return
	}
	_ = d.runtime.BeginStop(ctx, row)
}

func (d *deps) dependencyRow(
	ctx context.Context,
	declared domain.Namespace,
) (row domain.Namespace, state domain.ArrowState, err error) {
	row, err = d.arrow.ResolveCatalogued(ctx, declared)
	if err != nil {
		return "", "", err
	}
	state, err = d.runtime.GetState(ctx, row)
	return row, state, err
}

func (d *deps) isUsedBesides(
	ctx context.Context,
	ended domain.Namespace,
	dependency domain.Namespace,
) bool {
	parents, err := d.graph.GetDependents(ctx, dependency)
	if err != nil {
		slog.ErrorContext(ctx, "cascade: read dependents", "ns", dependency, "err", err)
		return true
	}
	others := slices.DeleteFunc(slices.Clone(parents), func(parent domain.Namespace) bool { return parent == ended })
	return countRunning(ctx, others, d.runtime.GetState) > 0
}

func (d *deps) maybeAutoUninstallStopped(
	ctx context.Context,
	ns domain.Namespace,
) {
	arrow, err := d.arrow.Get(ctx, ns)
	if err != nil || arrow == nil || arrow.UserInstalled {
		return
	}
	if d.isUsedBesides(ctx, ns, ns) {
		return
	}
	_ = d.runtime.BeginUninstall(ctx, ns, nil)
}

func (d *deps) onUninstallEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	plan, err := d.graph.Resolve(ctx, rt.Ref)
	if err != nil {
		return
	}
	pending := pendingOf(&rt)
	names := slices.Concat(pending.AddedDeps, pending.RemovedDeps)
	for _, entry := range plan {
		names = append(names, entry.Namespace)
	}
	for _, name := range joined(names) {
		d.removeUnused(ctx, rt.Ref, name)
	}
}

func (d *deps) removeUnused(
	ctx context.Context,
	uninstalled domain.Namespace,
	declared domain.Namespace,
) {
	row, state, err := d.dependencyRow(ctx, declared)
	if err != nil {
		return
	}
	if d.isUsedBesides(ctx, uninstalled, row) {
		return
	}
	arrow, err := d.arrow.Get(ctx, row)
	if err != nil || arrow == nil || arrow.UserInstalled {
		return
	}
	switch state {
	case domain.ArrowStateRunning, domain.ArrowStateStopping:
		_ = d.runtime.BeginStop(ctx, row)
	case domain.ArrowStateReady, domain.ArrowStateOutdated:
		_ = d.runtime.BeginUninstall(ctx, row, nil)
	case domain.ArrowStateAbsent,
		domain.ArrowStateInstalling,
		domain.ArrowStateUpdating,
		domain.ArrowStateDraining,
		domain.ArrowStateDetached,
		domain.ArrowStateUninstalling,
		domain.ArrowStateRemoved:
	}
}

func countRunning(
	ctx context.Context,
	nss []domain.Namespace,
	getState func(
		context.Context,
		domain.Namespace,
	) (domain.ArrowState, error),
) int {
	n := 0
	for _, ns := range nss {
		s, _ := getState(ctx, ns)
		if s != domain.ArrowStateAbsent && s != domain.ArrowStateRemoved && s != "" {
			n++
		}
	}
	return n
}
