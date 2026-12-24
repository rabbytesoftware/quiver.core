package deps

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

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
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("remove: get state: %w", err)
	}
	if state.IsActive() {
		return fmt.Errorf("remove: %w", apperrors.ErrStateViolation)
	}
	if err := d.refuseNeeded(ctx, ns); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	if err := d.withdraw(ctx, ns); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return d.arrow.Remove(ctx, ns)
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
