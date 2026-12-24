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
	arrow, err := d.arrow.Get(ctx, ns)
	if err != nil || arrow == nil || arrow.UserInstalled {
		return
	}
	parents, err := d.graph.GetDependents(ctx, ns)
	if err != nil || countRunning(ctx, parents, d.runtime.GetState) > 0 {
		return
	}
	if err := d.uninstallUnneeded(ctx, ns); err != nil {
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
	plan, err := d.graph.Resolve(ctx, gone)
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
	stays, err := d.staysWithout(ctx, depNs, gone)
	if err != nil || stays {
		return err
	}
	return d.retire(ctx, depNs, state)
}

func (d *deps) staysWithout(
	ctx context.Context,
	ns domain.Namespace,
	gone domain.Namespace,
) (bool, error) {
	parents, err := d.graph.GetDependents(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("who needs %s: %w", ns, err)
	}
	others := slices.DeleteFunc(slices.Clone(parents), func(parent domain.Namespace) bool { return parent == gone })
	if countRunning(ctx, others, d.runtime.GetState) > 0 {
		return true, nil
	}
	arrow, err := d.arrow.Get(ctx, ns)
	if errors.Is(err, apperrors.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", ns, err)
	}
	return arrow == nil || arrow.UserInstalled, nil
}

func (d *deps) retire(
	ctx context.Context,
	ns domain.Namespace,
	state domain.ArrowState,
) error {
	if state == domain.ArrowStateUninstalling {
		return nil
	}
	if state.CanBegin(domain.MethodUninstall) {
		return d.uninstallUnneeded(ctx, ns)
	}
	if state == domain.ArrowStateRunning {
		if err := d.runtime.BeginStop(ctx, ns); err != nil {
			return fmt.Errorf("stop %s: %w", ns, err)
		}
	}
	return fmt.Errorf("%s is %s and goes once it has ended: %w", ns, state, apperrors.ErrArrowRunning)
}

func (d *deps) uninstallUnneeded(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := d.withdraw(ctx, ns); err != nil {
		return fmt.Errorf("withdraw the job of %s: %w", ns, err)
	}
	if err := d.runtime.BeginUninstall(ctx, ns, nil); err != nil {
		return fmt.Errorf("uninstall %s: %w", ns, err)
	}
	return nil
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
