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
	err := s.nb.Release(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("forget runtime: release ports: %w", err)
	}
	exists, err := s.axRuntime.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("forget runtime: %w", err)
	}
	if exists {
		err = s.forgetRow(ctx, ns)
	}
	if err != nil {
		return err
	}
	s.recovery.Drop(ns)
	s.stopping.Changed(ns)
	s.printout.Remove(ctx, ns)
	return nil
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
