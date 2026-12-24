package arrow

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	asynxModels "github.com/char2cs/asynx/models"

	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (s *arrowService) RecordApp(
	ctx context.Context,
	ns domain.Namespace,
	placed *bool,
) error {
	_, err := s.axArrow.Send(ctx, arrowcmds.RecordApp{Namespace: ns, Placed: placed})
	if err != nil {
		return fmt.Errorf("record app %s: %w", ns, err)
	}
	return nil
}

func (s *arrowService) recordedApp(
	ctx context.Context,
	ns domain.Namespace,
) *bool {
	row, err := s.axArrow.Get(ctx, ns.String())
	if errors.Is(err, asynxModels.ErrNotFound) {
		return nil
	}
	if err != nil {
		slog.WarnContext(ctx, "arrow: whether an app was placed can't be read", "ns", ns, "err", err)
		return nil
	}
	return row.AppPlaced
}
