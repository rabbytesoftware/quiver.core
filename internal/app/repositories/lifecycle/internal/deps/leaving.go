package deps

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Leaving interface {
	RequireGoing(
		ctx context.Context,
		parent domain.Namespace,
	) error
	LeaveWithFamily(
		ctx context.Context,
		parent domain.Namespace,
		leave func(
			ctx context.Context,
		) error,
	) error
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
	mayGo := func(ctx context.Context) error { return d.requireLeaving(ctx, ns, vars) }
	begin := func(ctx context.Context) error { return d.runtime.BeginUninstall(ctx, ns, vars) }
	leave := func(ctx context.Context) error { return d.leave(ctx, ns, begin) }
	return d.family.Removal.RemoveWithParent(ctx, ns, mayGo, leave)
}

func (d *deps) requireLeaving(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	if err := d.family.Leaving.RequireGoing(ctx, ns); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	order := domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodUninstall, Variables: vars}
	if err := d.runtime.Prepare(ctx, order); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	return nil
}

func (d *deps) leave(
	ctx context.Context,
	ns domain.Namespace,
	begin func(
		ctx context.Context,
	) error,
) error {
	if err := d.family.Leaving.LeaveWithFamily(ctx, ns, begin); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	return nil
}
