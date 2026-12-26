package arrow_test

import (
	"context"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	eventsqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestMarkDropped_TheMarkGoesWhenAnotherArrowNamesTheDependency(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library@stable")
	const app = domain.Namespace("github.com/acme/app@stable")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	cat, err := arrowRepo.New(db, axArrow, &mocks.Vault{}, &mocks.Manifold{}, nil)
	require.NoError(t, err)
	_, err = axArrow.SendWait(t.Context(), arrowcmds.AddArrow{Namespace: library})
	require.NoError(t, err)

	require.NoError(t, cat.MarkDropped(t.Context(), library))
	dropped, err := cat.Get(t.Context(), library)
	require.NoError(t, err)
	naming := domain.Target{Tools: []domain.DependencyEdge{{Namespace: library}}}
	_, err = axArrow.SendWait(t.Context(), arrowcmds.AddArrow{
		Namespace: app, InstalledAt: time.Unix(1, 0), Targets: map[domain.OS]domain.Target{domain.CurrentOS(): naming},
	})
	require.NoError(t, err)
	axArrow.WaitPublish()
	kept, err := cat.Get(t.Context(), library)

	require.NoError(t, err)
	assert.True(t, dropped.Dropped)
	assert.False(t, kept.Dropped)
}

func TestMarkInstalled_ItNamesARowNobodyCanDecode_ItsOwnGoesOn(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library@stable")
	const app = domain.Namespace("github.com/acme/app@stable")
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	events, err := eventsqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	snapshots, err := eventsqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := bind.Build(asynx.New[domain.Arrow]().WithEventStore(events).WithSnapshotStore(snapshots), events, snapshots)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, ax.Shutdown(context.Background())) })
	catalog, err := arrowRepo.New(db, ax, &mocks.Vault{}, &mocks.Manifold{}, nil)
	require.NoError(t, err)
	ax.Ready()
	naming := map[domain.OS]domain.Target{domain.CurrentOS(): {Tools: []domain.DependencyEdge{{Namespace: library}}}}
	for _, added := range []arrowcmds.AddArrow{{Namespace: library}, {Namespace: app, Targets: naming}} {
		_, err = ax.SendWait(t.Context(), added)
		require.NoError(t, err)
	}
	require.NoError(t, db.Exec(`UPDATE catalog_arrow_versions SET manifest = '{' WHERE namespace = ?`, library.BareNamespace().String()).Error)

	require.NoError(t, catalog.MarkInstalled(t.Context(), app, time.Unix(100, 0)))
	require.NoError(t, catalog.MarkUserInstalled(t.Context(), app))

	row, err := catalog.Get(t.Context(), app)
	require.NoError(t, err)
	assert.True(t, row.UserInstalled)
	assert.Equal(t, time.Unix(100, 0).UTC(), row.InstalledAt.UTC())
}
