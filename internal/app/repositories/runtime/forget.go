package runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *runtimeRepository) Forget(
	ctx context.Context,
	ns domain.Namespace,
) error {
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
	return s.forgetRow(ctx, ns)
}

func (s *runtimeRepository) forgetRow(
	ctx context.Context,
	ns domain.Namespace,
) error {
	outside, release := outsideHandler(ctx)
	defer release()
	refused := s.axRuntime.Forget(outside, ns.String())
	if refused == nil {
		return nil
	}
	_, err := s.GetState(ctx, ns)
	if !errors.Is(err, apperrors.ErrStateUnreadable) {
		return apperrors.FromForget(refused)
	}
	if err := bind.Erase(ctx, s.axRuntime, ns.String()); err != nil {
		return fmt.Errorf("forget runtime: %w", err)
	}
	return nil
}
