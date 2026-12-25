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
		d.maybeAutoUninstallStopped(ctx, rt.Ref)
	case domain.MethodUninstall:
		d.onUninstallEnded(ctx, rt)
		d.lookAfterUninstall(ctx, rt)
		return
	case domain.MethodUpdate:
		d.updateEnded(ctx, rt)
	}
	d.lookAtDropped(ctx, rt.Ref)
}

func (d *deps) lookAtDropped(
	ctx context.Context,
	ns domain.Namespace,
) {
	if d.isMarked(ctx, ns) {
		d.family.Dropping.Arm()
	}
}

func (d *deps) lookAfterUninstall(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if rt.LastReturn.Succeeded() || !d.isMarked(ctx, rt.Ref) {
		d.family.Dropping.Arm()
	}
}

func (d *deps) isMarked(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	arrow, err := d.arrow.Get(ctx, ns)
	return err == nil && arrow != nil && arrow.Dropped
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
	if err := d.family.Removal.RetireOnceFree(ctx, ns, stillUnneeded); err != nil {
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
	if err != nil {
		return err
	}
	if !unneeded {
		d.lookAtDropped(ctx, depNs)
		return nil
	}
	return d.family.Removal.Retire(ctx, depNs, state, isUnneeded)
}

func (d *deps) isUnneeded(
	ctx context.Context,
	ns domain.Namespace,
	gone domain.Namespace,
) (bool, error) {
	arrow, err := d.arrow.Get(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) || err == nil && arrow == nil {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", ns, err)
	}
	if arrow.Dropped {
		return false, nil
	}
	needed, err := d.family.Keeping.IsNeeded(ctx, *arrow, gone)
	return err == nil && !needed, err
}
