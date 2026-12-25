package deps

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Leaving interface {
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
	TakeUnneeded(
		ctx context.Context,
		ns domain.Namespace,
	)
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
	d.leaving.Lock()
	defer d.leaving.Unlock()
	if err := d.refuseNeeded(ctx, ns); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	order := domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodUninstall, Variables: vars}
	if err := d.runtime.Prepare(ctx, order); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	if err := d.withdraw(ctx, ns); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	return d.runtime.BeginUninstall(ctx, ns, vars)
}

func (d *deps) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	ns, err := d.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	d.leaving.Lock()
	defer d.leaving.Unlock()
	err = d.requireAtRest(ctx, ns)
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		return d.takeOut(ctx, ns)
	}
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	if err := d.refuseNeeded(ctx, ns); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return d.takeOut(ctx, ns)
}

func (d *deps) takeOut(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := d.withdraw(ctx, ns); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return d.arrow.Remove(ctx, ns)
}

func (d *deps) requireAtRest(
	ctx context.Context,
	ns domain.Namespace,
) error {
	unsettled := d.runtime.Settle(ctx, ns)
	if err := d.refuseBusy(ctx, ns); err != nil {
		return errors.Join(err, unsettled)
	}
	if unsettled != nil {
		return fmt.Errorf("settle what its last run left: %w", unsettled)
	}
	return d.runtime.RequireEnded(ctx, ns)
}

func (d *deps) refuseBusy(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := d.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("get runtime: %w", err)
	}
	if rt == nil {
		return nil
	}
	if rt.State.IsActive() {
		return apperrors.ErrStateViolation
	}
	if rt.SideRun != nil {
		return apperrors.NewMethodRunning(rt.SideRun.Method)
	}
	return nil
}

func (d *deps) refuseNeeded(
	ctx context.Context,
	ns domain.Namespace,
) error {
	dependents, err := d.Dependents(ctx, ns)
	if err != nil {
		return fmt.Errorf("read dependents: %w", err)
	}
	if len(dependents) == 0 {
		return nil
	}
	return apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, dependents)
}
