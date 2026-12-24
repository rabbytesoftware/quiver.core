package runtime

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (s *runtimeRepository) IsAtRest(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	rt, err := s.GetRuntime(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("is %s at rest: %w", ns, err)
	}
	return rt == nil || isAtRest(*rt), nil
}

func (s *runtimeRepository) AwaitRest(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return s.stopping.Until(ctx, ns, func(ctx context.Context) (bool, error) { return s.IsAtRest(ctx, ns) })
}

func isAtRest(
	rt domainRuntime.ArrowRuntime,
) bool {
	return !rt.State.IsActive() && rt.State != domain.ArrowStateDetached && rt.Execution == nil && rt.SideRun == nil
}
