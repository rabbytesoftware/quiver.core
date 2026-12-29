// Package bind lets repositories register asynx durable subscribers and sync
// projections after the instance is built. Only its contract lives here; the
// routing is under internal/.
//
// asynx accepts both only on its Builder, and Build already starts
// redelivering what a crash left pending. The app container therefore builds
// each instance with one catch-all durable subscriber and one catch-all sync
// projection that forward to a router; repositories add their routes to it
// while the container is still wiring, and Ready releases the deliveries that
// waited meanwhile.
package bind

import (
	"context"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"gorm.io/gorm"

	eventstore "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind/internal/binder"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind/internal/bound"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind/internal/eraser"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind/internal/logged"
)

func Build[T any](
	builder *asynx.Builder[T],
	events asynxModels.Store,
	snapshots asynxModels.SnapshotStore,
) (Bound[T], error) {
	router := binder.New[T]()
	ax, err := builder.
		WithSubscriber(".*", router.DispatchDurable).
		WithSyncProjection(".*", router.DispatchSync).
		Build()
	if err != nil {
		return nil, fmt.Errorf("bind: build: %w", err)
	}

	var db *gorm.DB
	hosted, ok := events.(eventstore.Hosted)
	if ok {
		db = hosted.DB()
	}
	return bound.New(ax, router, db, eraser.New(events, snapshots)), nil
}

// Host returns the events database of ax, where its read model can live and
// commit with its events, or nil when ax was not built by Build or its store
// cannot host one.
func Host[T any](
	ax asynx.Asynx[T],
) *gorm.DB {
	b, ok := ax.(Bound[T])
	if !ok {
		return nil
	}
	return b.Host()
}

// OnEvent registers h to receive every event matching pattern, which is what
// asynx's Subscribe takes.
//
// On an instance built by Build the delivery is durable: it is retried with
// backoff and redelivered after a restart, so h must be idempotent on
// (AggregateID, Version). On any other asynx.Asynx it is a plain Subscribe
// whose handler failures are logged.
func OnEvent[T any](
	ax asynx.Asynx[T],
	pattern string,
	h asynxModels.DurableHandler[T],
) error {
	b, ok := ax.(Bound[T])
	if ok {
		return b.Durable(pattern, h)
	}
	_, err := ax.Subscribe(pattern, logged.Handler(h))
	if err != nil {
		return fmt.Errorf("bind: subscribe %s: %w", pattern, err)
	}
	return nil
}

// Projection registers fn as a sync projection for pattern when ax supports
// it and reports whether it did. When it returns false the caller keeps its
// own projection path.
func Projection[T any](
	ax asynx.Asynx[T],
	pattern string,
	fn SyncFn[T],
) (bool, error) {
	b, ok := ax.(Bound[T])
	if !ok {
		return false, nil
	}
	err := b.Sync(pattern, fn)
	if err != nil {
		return false, err
	}
	return true, nil
}

func Erase[T any](
	ctx context.Context,
	ax asynx.Asynx[T],
	aggregateID string,
) error {
	b, ok := ax.(Bound[T])
	if !ok {
		return fmt.Errorf("bind: erase %s: %w", aggregateID, ErrNotBound)
	}
	return b.Erase(ctx, aggregateID)
}
