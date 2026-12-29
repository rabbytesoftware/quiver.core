package bound

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind/internal/binder"
)

type Bound[T any] struct {
	asynx.Asynx[T]
	binder *binder.Binder[T]
	db     *gorm.DB
	eraser Eraser
}

func New[T any](
	ax asynx.Asynx[T],
	b *binder.Binder[T],
	db *gorm.DB,
	eraser Eraser,
) *Bound[T] {
	return &Bound[T]{Asynx: ax, binder: b, db: db, eraser: eraser}
}

// Durable adds a durable route to the binder.
func (b *Bound[T]) Durable(
	pattern string,
	fn asynxModels.DurableHandler[T],
) error {
	return b.binder.Durable(pattern, fn)
}

// Sync adds a sync-projection route to the binder.
func (b *Bound[T]) Sync(
	pattern string,
	fn binder.SyncFn[T],
) error {
	return b.binder.Sync(pattern, fn)
}

// Ready releases the instance's waiting durable deliveries.
func (b *Bound[T]) Ready() {
	b.binder.Ready()
}

// Host returns the events database, or nil when the store cannot host one.
func (b *Bound[T]) Host() *gorm.DB {
	return b.db
}

func (b *Bound[T]) Erase(
	ctx context.Context,
	aggregateID string,
) error {
	if err := b.eraser.Erase(ctx, aggregateID); err != nil {
		return err
	}
	if err := b.ResumeDeliveries(ctx); err != nil {
		slog.WarnContext(ctx, "bind: deliveries that wait can't all go on", "erased", aggregateID, "err", err)
	}
	if status := b.InspectDelivery(aggregateID); status.Parked {
		return fmt.Errorf("deliver to %s again: %w", aggregateID, cmp.Or(status.Cause, asynxModels.ErrDeliveryParked))
	}
	return nil
}
