package runtimeinternal

import (
	"context"
	"errors"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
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
		if !lostWriteRace(err) || !tick.Pause(ctx, wait) {
			return err
		}
		wait *= 2
	}
	_, err := axRuntime.Send(ctx, cmd)
	return err
}

// lostWriteRace still rules out ErrDispatcherClosed, which asynx reports only
// after the event was appended.
func lostWriteRace(
	err error,
) bool {
	return errors.Is(err, eventstoreSqlite.ErrVersionConflict) &&
		!errors.Is(err, asynxModels.ErrDispatcherClosed)
}
