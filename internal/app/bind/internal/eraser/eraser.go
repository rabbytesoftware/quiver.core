package eraser

import (
	"context"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"
)

const streamPrefix = "events:"

type Eraser interface {
	Erase(
		ctx context.Context,
		aggregateID string,
	) error
}

type eraser struct {
	events    asynxModels.Store
	snapshots asynxModels.SnapshotStore
}

func New(
	events asynxModels.Store,
	snapshots asynxModels.SnapshotStore,
) Eraser {
	return &eraser{events: events, snapshots: snapshots}
}

func (e *eraser) Erase(
	ctx context.Context,
	aggregateID string,
) error {
	if err := e.snapshots.Delete(ctx, aggregateID); err != nil {
		return fmt.Errorf("erase the snapshot of %s: %w", aggregateID, err)
	}
	err := e.events.Atomically(ctx, func(
		tx asynxModels.Tx,
	) error {
		if err := tx.DeleteStream(ctx, streamPrefix+aggregateID); err != nil {
			return err
		}
		return tx.DropDeliveries(ctx, aggregateID)
	})
	if err != nil {
		return fmt.Errorf("erase the events of %s: %w", aggregateID, err)
	}
	return nil
}
