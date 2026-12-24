package deps

import (
	"context"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) OnRuntimeEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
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
	if !d.isUnneeded(ctx, ns, "") {
		return
	}
	d.uninstallUnneeded(ctx, ns, "")
}

func (d *deps) onUninstallEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	plan, err := d.plans.Resolve(ctx, rt.Ref)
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
	if !d.isUnneeded(ctx, depNs, gone) {
		return
	}
	d.retire(ctx, depNs, gone, state)
}

func (d *deps) isWanted(
	ctx context.Context,
	ns domain.Namespace,
	arrow domain.Arrow,
) bool {
	if arrow.UserInstalled {
		return true
	}
	needed, err := d.family.Keeping.NeedsParent(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "retire a dependency: which extensions need it", "ns", ns, "err", err)
		return true
	}
	return needed
}

func (d *deps) retire(
	ctx context.Context,
	ns domain.Namespace,
	gone domain.Namespace,
	state domain.ArrowState,
) {
	if state.CanBegin(domain.MethodUninstall) {
		d.uninstallUnneeded(ctx, ns, gone)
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
	gone domain.Namespace,
) {
	if err := d.withdraw(ctx, ns); err != nil {
		slog.WarnContext(ctx, "retire a dependency: withdraw its job", "ns", ns, "err", err)
		return
	}
	isUnneeded := func(ctx context.Context) bool { return d.isUnneeded(ctx, ns, gone) }
	leave := func(ctx context.Context) error { return d.runtime.BeginUninstall(ctx, ns, nil) }
	d.family.Removal.RetireUnneeded(ctx, ns, isUnneeded, leave)
}

func (d *deps) isUnneeded(
	ctx context.Context,
	ns domain.Namespace,
	gone domain.Namespace,
) bool {
	parents, err := d.needs.GetDependents(ctx, ns)
	if err != nil {
		slog.ErrorContext(ctx, "retire a dependency: who needs it", "ns", ns, "err", err)
		return false
	}
	others := slices.DeleteFunc(slices.Clone(parents), func(parent domain.Namespace) bool { return parent == gone })
	if countRunning(ctx, others, d.runtime.GetState) > 0 {
		return false
	}
	arrow, err := d.arrow.Get(ctx, ns)
	return err == nil && arrow != nil && !d.isWanted(ctx, ns, *arrow)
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
