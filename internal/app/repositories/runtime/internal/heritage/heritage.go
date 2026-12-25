package heritage

import (
	"context"
	"errors"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Heritage interface {
	Inherit(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
}

type heritage struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	current   func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	forget func(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

func New(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	current func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error),
	forget func(
		ctx context.Context,
		ns domain.Namespace,
	) error,
) Heritage {
	return &heritage{axRuntime: axRuntime, current: current, forget: forget}
}

func (h *heritage) Inherit(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	left, err := h.current(ctx, from)
	if err == nil && left != nil {
		err = h.passOn(ctx, *left, to)
	}
	if err == nil && left != nil {
		err = h.forget(ctx, from)
	}
	if err != nil {
		return fmt.Errorf("inherit the state of %s by %s: %w", from, to, err)
	}
	return nil
}

func (h *heritage) passOn(
	ctx context.Context,
	left domainRuntime.ArrowRuntime,
	to domain.Namespace,
) error {
	heir, err := h.current(ctx, to)
	if err != nil || hasInherited(heir, left) {
		return err
	}
	if heir != nil && heir.State.IsInstalled() {
		return fmt.Errorf("%s is %s: %w", to, heir.State, apperrors.ErrAlreadyExists)
	}
	_, err = h.axRuntime.SendWait(ctx, runtimecmds.InheritState{Namespace: to, Left: left})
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
