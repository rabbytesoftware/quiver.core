package mocks

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/require"

	eventstoreSqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func NewDownloadQueue(
	t *testing.T,
) (queue downloadqueue.DownloadQueue, ready func()) {
	t.Helper()
	folder := t.TempDir()
	events, err := eventstoreSqlite.NewEventStore(filepath.Join(folder, "downloads.db"))
	require.NoError(t, err)
	snapshots, err := eventstoreSqlite.NewSnapshotStore(filepath.Join(folder, "downloads_snapshots.db"))
	require.NoError(t, err)
	ax, err := bind.Build(asynx.New[downloadjob.Queue]().WithEventStore(events).WithSnapshotStore(snapshots), events)
	require.NoError(t, err)
	t.Cleanup(func() {
		ax.Ready()
		_ = ax.Shutdown(context.Background())
		_ = events.Close()
		_ = snapshots.Close()
	})
	queue, err = downloadqueue.New(ax)
	require.NoError(t, err)
	return queue, ax.Ready
}
