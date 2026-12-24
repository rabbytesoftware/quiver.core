package projections

import (
	"context"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

type syncPortEvent struct {
	rm store.HostedPortStore
}

func SyncPortEvent(
	rm store.HostedPortStore,
) func(context.Context, asynxModels.Tx, asynxModels.Event[ports.PortAllocation]) error {
	return syncPortEvent{rm: rm}.handle
}

func (s syncPortEvent) handle(
	ctx context.Context,
	tx asynxModels.Tx,
	evt asynxModels.Event[ports.PortAllocation],
) error {
	switch evt.EventName {
	case ports.EventAllocated, ports.EventReassigned, ports.EventOpened, ports.EventClosed:
		return s.rm.SaveTx(ctx, tx, evt.Aggregate)
	case ports.EventDeallocated:
		return s.rm.DeleteTx(ctx, tx, evt.PreviousAggregate.Port)
	}
	return nil
}
