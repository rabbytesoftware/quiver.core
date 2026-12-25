package runtimeinternal

import (
	"context"
	"errors"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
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
	settling := ctx
	ctx = later.WithoutTurn(ctx)
	_, err := axRuntime.Send(ctx, cmd)
	wait := conflictRetryBackoff
	for attempt := 1; sqlite.IsLostRace(err) && attempt < conflictRetryAttempts && tick.Pause(ctx, wait); attempt++ {
		_, err = axRuntime.Send(ctx, cmd)
		wait *= 2
	}
	if err == nil {
		later.NoteWrite(settling)
	}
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
