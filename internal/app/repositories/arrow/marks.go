package arrow

import (
	"context"
	"errors"
	"fmt"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *arrowService) MarkInstalled(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	_, err := s.axArrow.Send(ctx, arrowcmds.MarkInstalled{
		Namespace:   ns,
		InstalledAt: at,
	})
	return err
}

func (s *arrowService) MarkUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	_, err := s.axArrow.Send(ctx, arrowcmds.MarkUninstalled{Namespace: ns})
	return err
}

func (s *arrowService) MarkLastUsed(
	ctx context.Context,
	ns domain.Namespace,
	at time.Time,
) error {
	_, err := s.axArrow.Send(ctx, arrowcmds.MarkLastUsed{
		Namespace:  ns,
		LastUsedAt: at,
	})
	return err
}

func (s *arrowService) MarkUserInstalled(
	ctx context.Context,
	ns domain.Namespace,
) error {
	current, err := s.axArrow.Get(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("mark user installed %s: %w", ns, advance.MapGetErr(err))
	}
	if err := s.ReleaseName(ctx, ns); err != nil {
		return fmt.Errorf("mark user installed %s: %w", ns, err)
	}
	if current.UserInstalled {
		return nil
	}
	_, err = s.axArrow.SendWait(ctx, arrowcmds.SetUserInstalled{Namespace: ns})
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("mark user installed %s: %w", ns, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("mark user installed %s: %w", ns, err)
}
