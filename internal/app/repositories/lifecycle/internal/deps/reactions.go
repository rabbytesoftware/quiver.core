package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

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
	unneeded, err := d.isUnneeded(ctx, ns, "")
	if err != nil || !unneeded {
		return
	}
	stillUnneeded := func(ctx context.Context) (bool, error) { return d.isUnneeded(ctx, ns, "") }
	if err := d.uninstallOnceFree(ctx, ns, stillUnneeded); err != nil {
		slog.WarnContext(ctx, "retire a dependency that has stopped", "ns", ns, "err", err)
	}
}

func (d *deps) onUninstallEnded(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if !rt.LastReturn.Succeeded() {
		return
	}
	if err := d.RetireNeedsOf(ctx, rt.Ref); err != nil {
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
	plan, err := d.plans.Resolve(ctx, gone)
	if err != nil {
		return fmt.Errorf("what %s needed: %w", gone, err)
	}
	left := []error{}
	for _, entry := range plan {
		left = append(left, d.retireWithout(ctx, entry.Namespace, gone))
	}
	return errors.Join(left...)
}

func (d *deps) retireWithout(
	ctx context.Context,
	declared domain.Namespace,
	gone domain.Namespace,
) error {
	depNs, err := d.arrow.ResolveCatalogued(ctx, declared)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find %s in the catalog: %w", declared, err)
	}
	state, err := d.runtime.GetState(ctx, depNs)
	if err != nil {
		return fmt.Errorf("state of %s: %w", depNs, err)
	}
	if needsInstall(state) {
		return nil
	}
	isUnneeded := func(ctx context.Context) (bool, error) { return d.isUnneeded(ctx, depNs, gone) }
	unneeded, err := isUnneeded(ctx)
	if err != nil || !unneeded {
		return err
	}
	return d.retire(ctx, depNs, state, isUnneeded)
}

func (d *deps) isWanted(
	ctx context.Context,
	ns domain.Namespace,
	arrow domain.Arrow,
) (bool, error) {
	if arrow.UserInstalled {
		return true, nil
	}
	needed, err := d.family.Keeping.NeedsParent(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("which extensions need %s: %w", ns, err)
	}
	return needed, nil
}

func (d *deps) retire(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	if state == domain.ArrowStateUninstalling {
		return nil
	}
	if state.CanBegin(domain.MethodUninstall) {
		return d.uninstallOnceFree(ctx, ns, isUnneeded)
	}
	if err := d.stopIfItRuns(ctx, ns, state); err != nil {
		return err
	}
	return fmt.Errorf("%s is %s and goes once it has ended: %w", ns, state, apperrors.ErrArrowRunning)
}

func (d *deps) stopIfItRuns(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
) error {
	if state != domain.ArrowStateRunning {
		return nil
	}
	if err := d.runtime.BeginStop(ctx, ns); err != nil {
		return fmt.Errorf("stop %s: %w", ns, err)
	}
	return nil
}

func (d *deps) uninstallOnceFree(
	ctx context.Context,
	ns domain.Namespace,
	isUnneeded func(
		ctx context.Context,
	) (bool, error),
) error {
	if err := d.withdraw(ctx, ns); err != nil {
		return fmt.Errorf("withdraw the job of %s: %w", ns, err)
	}
	leave := func(ctx context.Context) error { return d.runtime.BeginUninstall(ctx, ns, nil) }
	if err := d.family.Removal.RetireUnneeded(ctx, ns, isUnneeded, leave); err != nil {
		return fmt.Errorf("uninstall %s: %w", ns, err)
	}
	return nil
}

func (d *deps) isUnneeded(
	ctx context.Context,
	ns domain.Namespace,
	gone domain.Namespace,
) (bool, error) {
	parents, err := d.needs.GetDependents(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("who needs %s: %w", ns, err)
	}
	others := slices.DeleteFunc(slices.Clone(parents), func(parent domain.Namespace) bool { return parent == gone })
	if countRunning(ctx, others, d.runtime.GetState) > 0 {
		return false, nil
	}
	arrow, err := d.arrow.Get(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) || err == nil && arrow == nil {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", ns, err)
	}
	wanted, err := d.isWanted(ctx, ns, *arrow)
	return err == nil && !wanted, err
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
