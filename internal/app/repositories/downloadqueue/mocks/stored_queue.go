package mocks

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/char2cs/asynx"

	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type StoredQueue struct {
	downloadqueue.DownloadQueue

	ax        bind.Bound[downloadjob.Queue]
	events    eventstoreSqlite.Store
	snapshots eventstoreSqlite.SnapshotStore
}

func OpenQueue(
	folder string,
) (*StoredQueue, error) {
	events, err := eventstoreSqlite.NewEventStore(filepath.Join(folder, "downloads.db"))
	if err != nil {
		return nil, fmt.Errorf("open queue: %w", err)
	}
	snapshots, err := eventstoreSqlite.NewSnapshotStore(filepath.Join(folder, "downloads_snapshots.db"))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open queue: %w", err), events.Close())
	}
	ax, err := bind.Build(asynx.New[downloadjob.Queue]().WithEventStore(events).WithSnapshotStore(snapshots), events, snapshots)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open queue: %w", err), events.Close(), snapshots.Close())
	}
	queue, err := downloadqueue.New(ax)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open queue: %w", err), events.Close(), snapshots.Close())
	}
	return &StoredQueue{DownloadQueue: queue, ax: ax, events: events, snapshots: snapshots}, nil
}

func (q *StoredQueue) Ready() {
	q.ax.Ready()
}

func (q *StoredQueue) Close(
	ctx context.Context,
) error {
	q.ax.Ready()
	return errors.Join(q.Shutdown(ctx), q.events.Close(), q.snapshots.Close())
}
