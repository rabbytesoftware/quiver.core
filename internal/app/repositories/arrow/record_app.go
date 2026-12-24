package arrow

import (
	"context"
	"fmt"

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
