package launch

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type guarded struct {
	Launch
	requireEnded func(
		ctx context.Context,
		ns domain.Namespace,
	) error
	settle func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func Guarded(
	launch Launch,
	requireEnded func(
		ctx context.Context,
		ns domain.Namespace,
	) error,
	settle func(
		ctx context.Context,
		ns domain.Namespace,
	) error,
) Launch {
	return &guarded{Launch: launch, requireEnded: requireEnded, settle: settle}
}

func (g *guarded) requireFree(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := g.settle(ctx, ns); err != nil {
		return err
	}
	return g.requireEnded(ctx, ns)
}

func (g *guarded) BeginStop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := g.settle(ctx, ns); err != nil {
		return err
	}
	return g.Launch.BeginStop(ctx, ns)
}

func (g *guarded) Prepare(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if err := g.requireFree(ctx, order.Namespace); err != nil {
		return err
	}
	return g.Launch.Prepare(ctx, order)
}

func (g *guarded) BeginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if err := g.requireFree(ctx, order.Namespace); err != nil {
		return err
	}
	return g.Launch.BeginInstall(ctx, order)
}

func (g *guarded) BeginUpdate(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	if err := g.requireFree(ctx, order.Namespace); err != nil {
		return err
	}
	return g.Launch.BeginUpdate(ctx, order)
}

func (g *guarded) BeginUninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	if err := g.requireFree(ctx, ns); err != nil {
		return err
	}
	return g.Launch.BeginUninstall(ctx, ns, vars)
}

func (g *guarded) BeginExecution(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	vars map[string]string,
) error {
	if err := g.requireFree(ctx, ns); err != nil {
		return err
	}
	return g.Launch.BeginExecution(ctx, ns, method, vars)
}

func (g *guarded) BeginService(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if err := g.requireFree(ctx, ns); err != nil {
		return err
	}
	return g.Launch.BeginService(ctx, ns)
}
