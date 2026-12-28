package runtime

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *runtimeRepository) Forget(ctx context.Context, ns domain.Namespace) error {
	if s.netbridge != nil {
		if err := s.netbridge.DeallocateByOwner(ctx, ns.String()); err != nil {
			return fmt.Errorf("forget runtime: release ports: %w", err)
		}
	}
	exists, err := s.axRuntime.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("forget runtime: %w", err)
	}
	if !exists {
		return nil
	}
	return apperrors.FromForget(s.axRuntime.Forget(ctx, ns.String()))
}
