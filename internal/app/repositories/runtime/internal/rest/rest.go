package rest

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Rest interface {
	IsAtRest(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	AwaitRest(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type rest struct {
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	until func(
		ctx context.Context,
		ns domain.Namespace,
		isOver func(
			ctx context.Context,
		) (bool, error),
	) error
}

func New(
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
	until func(
		ctx context.Context,
		ns domain.Namespace,
		isOver func(
			ctx context.Context,
		) (bool, error),
	) error,
) Rest {
	return &rest{current: current, until: until}
}

func (r *rest) IsAtRest(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	rt, err := r.current(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("is %s at rest: %w", ns, err)
	}
	return rt == nil || isAtRest(*rt), nil
}

func (r *rest) AwaitRest(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return r.until(ctx, ns, func(ctx context.Context) (bool, error) { return r.IsAtRest(ctx, ns) })
}

func isAtRest(
	rt domainRuntime.ArrowRuntime,
) bool {
	return !rt.State.IsActive() && rt.State != domain.ArrowStateDetached && rt.Execution == nil && rt.SideRun == nil
}
