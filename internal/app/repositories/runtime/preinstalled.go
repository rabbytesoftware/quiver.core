package runtime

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

func MarkPreinstalled(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) func(ctx context.Context, ns domain.Namespace) error {
	return func(ctx context.Context, ns domain.Namespace) error {
		return markPreinstalled(ctx, axRuntime, ns)
	}
}

func markPreinstalled(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) error {
	_, err := axRuntime.SendWait(ctx, runtimecmds.RecordPreinstalled{Namespace: ns})
	if err == nil {
		return nil
	}
	if errors.Is(err, asynxModels.ErrValidation) || errors.Is(err, asynxModels.ErrPipelineFailed) {
		return fmt.Errorf("mark preinstalled %s: %w", ns, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("mark preinstalled %s: %w", ns, err)
}

func ForgetPreinstalled(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) func(ctx context.Context, ns domain.Namespace) error {
	return func(ctx context.Context, ns domain.Namespace) error {
		return forgetPreinstalled(ctx, axRuntime, ns)
	}
}

func forgetPreinstalled(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) error {
	exists, err := axRuntime.Exists(ctx, ns.String())
	if err != nil {
		return fmt.Errorf("forget preinstalled %s: %w", ns, err)
	}
	if !exists {
		return nil
	}
	if err := axRuntime.Forget(ctx, ns.String()); err != nil {
		return fmt.Errorf("forget preinstalled %s: %w", ns, err)
	}
	return nil
}
