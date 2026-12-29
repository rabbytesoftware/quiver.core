package projections

import (
	"context"
	"log/slog"

	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/ports"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/store"
)

func HandlePortEvent(
	rm store.PortStore,
) func(context.Context, asynxModels.Event[ports.PortAllocation]) {
	return func(
		ctx context.Context,
		evt asynxModels.Event[ports.PortAllocation],
	) {
		logUnprojected(ctx, evt, applyPortEvent(ctx, rm, evt))
	}
}

func logUnprojected(
	ctx context.Context,
	evt asynxModels.Event[ports.PortAllocation],
	err error,
) {
	if err == nil {
		return
	}
	slog.ErrorContext(ctx, "netbridge: port event not projected", "event", evt.EventName, "port", evt.AggregateID, "err", err)
}

func applyPortEvent(
	ctx context.Context,
	rm store.PortStore,
	evt asynxModels.Event[ports.PortAllocation],
) error {
	switch evt.EventName {
	case ports.EventAllocated, ports.EventReassigned, ports.EventOpened, ports.EventClosed:
		return rm.Save(ctx, evt.Aggregate)
	case ports.EventDeallocated:
		return rm.Delete(ctx, evt.PreviousAggregate.Port)
	}
	return nil
}
