package runtime

import (
	"context"
	"errors"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (s *runtimeRepository) SettleDepSync(
	ctx context.Context,
	ns domain.Namespace,
	pending domainRuntime.DepSyncInfo,
) error {
	current, err := s.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("settle dep sync %s: %w", ns, err)
	}
	if current == nil || (current.PendingDepSync == nil && len(pending.All()) == 0) {
		return nil
	}

	sendCtx, release := outsideHandler(ctx)
	defer release()
	_, err = s.axRuntime.SendWait(sendCtx, runtimecmds.SettleDepSync{Namespace: ns, Pending: pending})
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("settle dep sync %s: %w", ns, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("settle dep sync %s: %w", ns, err)
}
