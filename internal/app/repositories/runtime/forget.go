package runtime

import (
	"context"
	"fmt"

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
		err = s.axRuntime.Forget(ctx, ns.String())
	}
	if err != nil {
		return apperrors.FromForget(err)
	}
	s.stopping.Changed(ns)
	s.printout.Remove(ctx, ns)
	return nil
}
