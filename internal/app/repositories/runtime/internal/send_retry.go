package runtimeinternal

import (
	"context"
	"errors"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/writerace"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	conflictRetryAttempts = 5
	conflictRetryBackoff  = 10 * time.Millisecond
)

func SendRetryingConflicts(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) error {
	wait := conflictRetryBackoff
	for range conflictRetryAttempts - 1 {
		_, err := axRuntime.Send(ctx, cmd)
		if !writerace.Lost(err) || !tick.Pause(ctx, wait) {
			return err
		}
		wait *= 2
	}
	_, err := axRuntime.Send(ctx, cmd)
	return err
}

func isRefusedByAGoneRow(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	refusal error,
) bool {
	if !errors.Is(refusal, asynxModels.ErrValidation) {
		return false
	}
	isThere, err := axRuntime.Exists(ctx, ns.String())
	return err == nil && !isThere
}
