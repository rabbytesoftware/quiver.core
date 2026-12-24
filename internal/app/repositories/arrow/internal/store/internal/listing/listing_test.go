package listing_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/listing"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestListing(
	t *testing.T,
) {
	installed := domain.Arrow{Namespace: "github.com/user/app@v1.0.0", ArrowMeta: domain.ArrowMeta{Name: "App"}, UserInstalled: true}
	older := domain.Arrow{Namespace: "github.com/user/app@v0.9.0", ArrowMeta: domain.ArrowMeta{Name: "Old App"}}
	dependency := domain.Arrow{Namespace: "github.com/user/lib@v2.0.0", ArrowMeta: domain.ArrowMeta{Name: "Lib"}}
	appView := models.ArrowView{
		Namespace: "github.com/user/app",
		Metadata:  installed,
		Versions: []models.VersionView{
			{Namespace: installed.Namespace, Metadata: installed, State: domain.ArrowStateAbsent},
			{Namespace: older.Namespace, Metadata: older, State: domain.ArrowStateAbsent},
		},
	}
	libView := models.ArrowView{
		Namespace: "github.com/user/lib",
		Metadata:  dependency,
		Versions:  []models.VersionView{{Namespace: dependency.Namespace, Metadata: dependency, State: domain.ArrowStateAbsent}},
	}
	yes, no := true, false

	testCases := []struct {
		name          string
		seeded        []domain.Arrow
		userInstalled *bool
		want          []models.ArrowView
	}{
		{name: "an empty catalog", want: []models.ArrowView{}},
		{name: "every arrow", seeded: []domain.Arrow{installed, older, dependency}, want: []models.ArrowView{appView, libView}},
		{name: "the ones the user installed", seeded: []domain.Arrow{installed, older, dependency}, userInstalled: &yes, want: []models.ArrowView{appView}},
		{name: "the ones the user did not install", seeded: []domain.Arrow{installed, older, dependency}, userInstalled: &no, want: []models.ArrowView{libView}},
		{name: "none installed by the user", seeded: []domain.Arrow{dependency}, userInstalled: &yes, want: []models.ArrowView{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStorage(t)
			seed(t, db, tc.seeded...)

			got, err := listing.Listing(context.Background(), db, tc.userInstalled)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestListing_StorageFails_ReturnsTheError(
	t *testing.T,
) {
	_, err := listing.Listing(context.Background(), closedStorage(t), nil)

	require.ErrorContains(t, err, "storage: find all")
}

func openStorage(
	t *testing.T,
) storage.Store {
	t.Helper()
	conn, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapterSQLite.CloseDB(conn) })
	db, err := storage.New(conn)
	require.NoError(t, err)
	return db
}

func closedStorage(
	t *testing.T,
) storage.Store {
	t.Helper()
	conn, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	db, err := storage.New(conn)
	require.NoError(t, err)
	require.NoError(t, adapterSQLite.CloseDB(conn))
	return db
}

func seed(
	t *testing.T,
	db storage.Store,
	arrows ...domain.Arrow,
) {
	t.Helper()
	for _, arrow := range arrows {
		require.NoError(t, db.SaveVersion(context.Background(), arrow.Namespace, arrow))
	}
}
