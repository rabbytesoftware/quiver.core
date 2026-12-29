package runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *runtimeRepository) EndProgram(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := s.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("end program: %w", err)
	}
	if rt == nil || s.wizard == nil {
		return nil
	}
	return runtimeinternal.EndProgram(ctx, s.wizard, *rt)
}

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
	refused := s.axRuntime.Forget(ctx, ns.String())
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
