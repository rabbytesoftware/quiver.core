package runtimeinternal

import (
	"context"
	"errors"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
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
		if !lostWriteRace(err) || !waited(ctx, wait) {
			return err
		}
		wait *= 2
	}
	_, err := axRuntime.Send(ctx, cmd)
	return err
}

func waited(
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

// lostWriteRace still rules out ErrDispatcherClosed, which asynx reports only
// after the event was appended.
func lostWriteRace(
	err error,
) bool {
	return errors.Is(err, eventstoreSqlite.ErrVersionConflict) &&
		!errors.Is(err, asynxModels.ErrDispatcherClosed)
}
