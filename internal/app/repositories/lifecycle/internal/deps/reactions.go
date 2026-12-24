package deps

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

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
		d.maybeAutoUninstallStopped(ctx, rt.Ref)
	case domain.MethodUninstall:
		d.onUninstallEnded(ctx, rt)
	case domain.MethodUpdate:
		d.updateEnded(ctx, rt)
	}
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
	if !rt.LastReturn.Succeeded() {
		return
	}
	if err := d.RetireNeedsOf(ctx, rt.Ref); err != nil {
		slog.WarnContext(ctx, "retire what an arrow needed: tried again at the next start", "ns", rt.Ref, "err", err)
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
	plan, err := d.graph.Resolve(ctx, gone)
	if err != nil {
		return fmt.Errorf("what %s needed: %w", gone, err)
	}
	for _, entry := range plan {
		d.retireWithout(ctx, entry.Namespace, gone)
	}
	return nil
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
		s, err := getState(ctx, ns)
		if err == nil && needsFiles(s) {
			continue
		}
		n++
	}
	return n
}
