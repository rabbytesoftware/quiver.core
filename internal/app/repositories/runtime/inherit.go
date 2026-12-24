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

func (s *runtimeRepository) Inherit(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	left, err := s.GetRuntime(ctx, from)
	if err == nil && left != nil {
		err = s.passOn(ctx, *left, to)
	}
	if err == nil && left != nil {
		err = s.Forget(ctx, from)
	}
	if err != nil {
		return fmt.Errorf("inherit the state of %s by %s: %w", from, to, err)
	}
	return nil
}

func (s *runtimeRepository) passOn(
	ctx context.Context,
	left domainRuntime.ArrowRuntime,
	to domain.Namespace,
) error {
	heir, err := s.GetRuntime(ctx, to)
	if err != nil || hasInherited(heir, left) {
		return err
	}
	if heir != nil && heir.State.IsInstalled() {
		return fmt.Errorf("%s is %s: %w", to, heir.State, apperrors.ErrAlreadyExists)
	}
	_, err = s.axRuntime.SendWait(ctx, runtimecmds.InheritState{Namespace: to, Left: left})
	if errors.Is(err, asynxModels.ErrValidation) {
		return fmt.Errorf("%w: %w", apperrors.ErrStateViolation, err)
	}
	return err
}

func hasInherited(
	heir *domainRuntime.ArrowRuntime,
	left domainRuntime.ArrowRuntime,
) bool {
	if heir == nil || heir.LastReturn == nil || left.LastReturn == nil {
		return false
	}
	return heir.State.IsInstalled() && heir.LastReturn.ExecutionID == left.LastReturn.ExecutionID
}
