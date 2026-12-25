package eraser_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	eventstore "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind/internal/eraser"
)

type count struct{ N int }

type raise struct{ id string }

func (r raise) AggregateID() string {
	return r.id
}

func (r raise) EventName() string {
	return "count.raised." + r.id
}

func (r raise) ShouldSnapshot() bool {
	return true
}

func (r raise) Validate(
	*count,
) error {
	return nil
}

func (r raise) EmitEvent(
	current *count,
) count {
	if current == nil {
		return count{N: 1}
	}
	return count{N: current.N + 1}
}

type shelf struct {
	events    eventstore.Store
	snapshots eventstore.SnapshotStore
	counts    asynx.Asynx[count]
}

func open(
	t *testing.T,
) shelf {
	t.Helper()
	folder := t.TempDir()
	events, err := eventstore.NewEventStore(filepath.Join(folder, "events.db"))
	require.NoError(t, err)
	snapshots, err := eventstore.NewSnapshotStore(filepath.Join(folder, "snapshots.db"))
	require.NoError(t, err)
	counts, err := asynx.New[count]().WithEventStore(events).WithSnapshotStore(snapshots).Build()
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, counts.Shutdown(context.Background()))
		assert.NoError(t, events.Close())
		assert.NoError(t, snapshots.Close())
	})
	return shelf{events: events, snapshots: snapshots, counts: counts}
}

func (s shelf) spoil(
	t *testing.T,
	id string,
) {
	t.Helper()
	require.NoError(t, s.snapshots.Delete(t.Context(), id))
	require.NoError(t, s.events.Atomically(t.Context(), func(
		tx asynxModels.Tx,
	) error {
		return tx.Append(t.Context(), "events:"+id, 1, []byte("not a fact"))
	}))
}

func TestErase_WhatNobodyCanDecodeIsGoneAndTheRestStays(
	t *testing.T,
) {
	s := open(t)
	_, err := s.counts.SendWait(t.Context(), raise{id: "sound"})
	require.NoError(t, err)
	s.spoil(t, "spoiled")
	_, err = s.counts.Get(t.Context(), "spoiled")
	require.Error(t, err)
	require.Error(t, s.counts.Forget(t.Context(), "spoiled"))

	require.NoError(t, eraser.New(s.events, s.snapshots).Erase(t.Context(), "spoiled"))

	_, err = s.counts.Get(t.Context(), "spoiled")
	require.ErrorIs(t, err, asynxModels.ErrNotFound)
	_, err = s.counts.SendWait(t.Context(), raise{id: "spoiled"})
	require.NoError(t, err)
	for _, id := range []string{"spoiled", "sound"} {
		got, err := s.counts.Get(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, count{N: 1}, got, id)
	}
}

func TestErase_AStoreThatRefuses_IsAnError(
	t *testing.T,
) {
	open := func() (eventstore.Store, eventstore.SnapshotStore) {
		events, err := eventstore.NewEventStore(":memory:")
		require.NoError(t, err)
		snapshots, err := eventstore.NewSnapshotStore(":memory:")
		require.NoError(t, err)
		return events, snapshots
	}
	events, closed := open()
	require.NoError(t, closed.Close())
	require.Error(t, eraser.New(events, closed).Erase(t.Context(), "a"))

	gone, snapshots := open()
	require.NoError(t, gone.Close())
	require.Error(t, eraser.New(gone, snapshots).Erase(t.Context(), "a"))
}
