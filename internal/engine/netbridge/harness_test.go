package netbridge_test

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
)

type earlierPort struct {
	Port      int `gorm:"primaryKey"`
	Protocol  string
	OwnerKey  string
	Forwarded bool
}

func (earlierPort) TableName() string { return "port_allocations" }

type allocateEarlierPort struct {
	earlierPort
}

func (a allocateEarlierPort) AggregateID() string { return strconv.Itoa(a.Port) }

func (allocateEarlierPort) EventName() string { return "port.Allocated" }

func (allocateEarlierPort) ShouldSnapshot() bool { return true }

func (allocateEarlierPort) Validate(
	_ *earlierPort,
) error {
	return nil
}

func (a allocateEarlierPort) EmitEvent(
	_ *earlierPort,
) earlierPort {
	return a.earlierPort
}

func allocateAsEarlier(
	t *testing.T,
	dir string,
	number int,
	owner string,
) {
	t.Helper()
	events, err := sqlite.NewEventStore(filepath.Join(dir, "events.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, events.Close()) }()
	snapshots, err := sqlite.NewSnapshotStore(filepath.Join(dir, "snapshots.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, snapshots.Close()) }()
	ax, err := asynx.New[earlierPort]().WithEventStore(events).WithSnapshotStore(snapshots).Build()
	require.NoError(t, err)
	port := earlierPort{Port: number, Protocol: "tcp", OwnerKey: owner, Forwarded: true}

	_, err = ax.Send(context.Background(), allocateEarlierPort{earlierPort: port})

	require.NoError(t, err)
	require.NoError(t, ax.Shutdown(context.Background()))
	hosted, ok := events.(sqlite.Hosted)
	require.True(t, ok)
	require.NoError(t, hosted.DB().AutoMigrate(&earlierPort{}))
	require.NoError(t, hosted.DB().Create(&port).Error)
}
