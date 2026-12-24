package runtimeinternal

import (
	"context"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/writerace"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	conflictRetryAttempts = 5
	conflictRetryBackoff  = 10 * time.Millisecond
)

func sendRetryingConflicts(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) error {
	_, err := axRuntime.Send(ctx, cmd)
	wait := conflictRetryBackoff
	for attempt := 1; writerace.Lost(err) && attempt < conflictRetryAttempts && passes(ctx, wait); attempt++ {
		_, err = axRuntime.Send(ctx, cmd)
		wait *= 2
	}
	return err
}

func passes(
	ctx context.Context,
	wait time.Duration,
) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}
