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

func (d *deps) onStopEnded(ctx context.Context, rt domainRuntime.ArrowRuntime) {
	plan, err := d.graph.Resolve(ctx, rt.Ref)
	if err != nil {
		return
	}

	for _, entry := range plan {
		if entry.Type != domain.ServiceDep {
			continue
		}
		depNs := entry.Namespace
		state, stateErr := d.runtime.GetState(ctx, depNs)
		if stateErr != nil {
			continue
		}
		if state != domain.ArrowStateRunning && state != domain.ArrowStateStopping {
			continue
		}

		parents, parentsErr := d.graph.GetDependents(ctx, depNs)
		if parentsErr != nil {
			slog.ErrorContext(ctx, "onStopEnded: GetDependents failed", "ns", depNs, "err", parentsErr)
			continue
		}

		filteredParents := make([]domain.Namespace, 0, len(parents))
		for _, p := range parents {
			if p != rt.Ref {
				filteredParents = append(filteredParents, p)
			}
		}

		if countRunning(ctx, filteredParents, d.runtime.GetState) == 0 {
			_ = d.runtime.BeginStop(ctx, depNs)
		}
	}

	// After cascading stops, check if the arrow that just stopped is itself
	// an orphaned non-user-installed dep that should be auto-uninstalled.
	d.maybeAutoUninstallStopped(ctx, rt.Ref)
}

func (d *deps) maybeAutoUninstallStopped(
	ctx context.Context,
	ns domain.Namespace,
) {
	arrow, err := d.arrow.Get(ctx, ns)
	if err != nil || arrow == nil || arrow.UserInstalled {
		return
	}
	parents, err := d.graph.GetDependents(ctx, ns)
	if err != nil || countRunning(ctx, parents, d.runtime.GetState) > 0 {
		return
	}
	d.uninstallUnneeded(ctx, ns)
}

func (d *deps) onUninstallEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	plan, err := d.graph.Resolve(ctx, rt.Ref)
	if err != nil {
		return
	}
	for _, entry := range plan {
		d.retireWithout(ctx, entry.Namespace, rt.Ref)
	}
}

func (d *deps) retireWithout(
	ctx context.Context,
	declared domain.Namespace,
	gone domain.Namespace,
) {
	depNs, err := d.arrow.ResolveCatalogued(ctx, declared)
	if err != nil {
		return
	}
	state, err := d.runtime.GetState(ctx, depNs)
	if err != nil || needsInstall(state) {
		return
	}
	parents, err := d.graph.GetDependents(ctx, depNs)
	if err != nil {
		slog.ErrorContext(ctx, "retire a dependency: who needs it", "ns", depNs, "err", err)
		return
	}
	others := slices.DeleteFunc(slices.Clone(parents), func(parent domain.Namespace) bool { return parent == gone })
	if countRunning(ctx, others, d.runtime.GetState) > 0 {
		return
	}
	arrow, err := d.arrow.Get(ctx, depNs)
	if err != nil || arrow == nil || arrow.UserInstalled {
		return
	}
	d.retire(ctx, depNs, state)
}

func (d *deps) retire(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
) {
	if state.CanBegin(domain.MethodUninstall) {
		d.uninstallUnneeded(ctx, ns)
		return
	}
	if state != domain.ArrowStateRunning && state != domain.ArrowStateStopping {
		return
	}
	if err := d.runtime.BeginStop(ctx, ns); err != nil {
		slog.WarnContext(ctx, "retire a dependency: stop", "ns", ns, "err", err)
	}
}

func (d *deps) uninstallUnneeded(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := d.withdraw(ctx, ns); err != nil {
		slog.WarnContext(ctx, "retire a dependency: withdraw its job", "ns", ns, "err", err)
		return
	}
	if err := d.runtime.BeginUninstall(ctx, ns, nil); err != nil {
		slog.WarnContext(ctx, "retire a dependency: uninstall", "ns", ns, "err", err)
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
