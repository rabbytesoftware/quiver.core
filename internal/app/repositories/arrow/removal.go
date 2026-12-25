package arrow

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func (s *arrowService) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	exists, err := s.axArrow.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	if !exists {
		return fmt.Errorf("remove: %w", apperrors.ErrNotFound)
	}
	if err := s.orderRemoval(ctx, ns); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return s.Forget(ctx, ns)
}

func (s *arrowService) orderRemoval(
	ctx context.Context,
	ns domain.Namespace,
) error {
	if s.folders == nil {
		return nil
	}
	err := s.folders.OrderRemoval(ctx, ns)
	hasNoFolder := errors.Is(err, vault.ErrInvalidNamespace)
	if err == nil || hasNoFolder {
		return nil
	}
	return fmt.Errorf("order the removal of its folder: %w: %w", apperrors.ErrWorkDirUnavailable, err)
}
