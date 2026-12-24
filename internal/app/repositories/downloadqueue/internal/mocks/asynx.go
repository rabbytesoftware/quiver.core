package mocks

import (
	"context"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Asynx struct {
	asynx.Asynx[downloadjob.Queue]

	Conflicts int
	GetErr    error
	Sent      int
}

func (a *Asynx) Send(
	ctx context.Context,
	cmd asynxModels.Command[downloadjob.Queue],
) (asynxModels.Event[downloadjob.Queue], error) {
	a.Sent++
	if a.Sent <= a.Conflicts {
		return asynxModels.Event[downloadjob.Queue]{}, eventstoreSqlite.ErrVersionConflict
	}
	return a.Asynx.Send(ctx, cmd)
}

func (a *Asynx) Get(
	ctx context.Context,
	id string,
) (downloadjob.Queue, error) {
	if a.GetErr != nil {
		return downloadjob.Queue{}, a.GetErr
	}
	return a.Asynx.Get(ctx, id)
}
