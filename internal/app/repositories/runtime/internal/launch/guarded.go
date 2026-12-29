package launch

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type guarded struct {
	Launch
	requireEnded func(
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
) Launch {
	return &guarded{Launch: launch, requireEnded: requireEnded}
}

func (g *guarded) BeginInstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	if err := g.requireEnded(ctx, ns); err != nil {
		return err
	}
	return g.Launch.BeginInstall(ctx, ns, vars)
}

func (g *guarded) BeginUpdate(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
	targetRef string,
) error {
	if err := g.requireEnded(ctx, ns); err != nil {
		return err
	}
	return g.Launch.BeginUpdate(ctx, ns, vars, targetRef)
}

func (g *guarded) BeginUninstall(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) error {
	if err := g.requireEnded(ctx, ns); err != nil {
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
	if err := g.requireEnded(ctx, ns); err != nil {
		return err
	}
	return g.Launch.BeginExecution(ctx, ns, method, vars)
}
