package search_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/search"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestSearch(
	t *testing.T,
) {
	arrow := domain.Arrow{
		Namespace: "github.com/user/pkg@v1.0.0",
		ArrowMeta: domain.ArrowMeta{Name: "Searchable Pkg"},
		Targets:   map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}},
		Extends:   &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"},
	}
	hit := models.CatalogHit{
		Namespace:  "github.com/user/pkg",
		Metadata:   arrow,
		Versions:   []domain.Arrow{arrow},
		Refs:       []string{"v1.0.0"},
		Provenance: models.ProvenanceDependency,
	}

	testCases := []struct {
		name  string
		query models.SearchQuery
		want  []models.CatalogHit
	}{
		{name: "a match", query: models.SearchQuery{Text: "Searchable"}, want: []models.CatalogHit{hit}},
		{name: "no match", query: models.SearchQuery{Text: "absent"}, want: []models.CatalogHit{}},
		{
			name:  "an extension of the arrow asked about",
			query: models.SearchQuery{Text: "Searchable", Extends: "github.com/char2cs/crowbar", ExtensionType: "theme"},
			want:  []models.CatalogHit{hit},
		},
		{
			name:  "an extension of another type",
			query: models.SearchQuery{Text: "Searchable", Extends: "github.com/char2cs/crowbar", ExtensionType: "extension"},
			want:  []models.CatalogHit{},
		},
		{name: "a match on another system", query: models.SearchQuery{Text: "Searchable", OS: domain.OSWindowsAMD64}, want: []models.CatalogHit{}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStorage(t)
			require.NoError(t, db.SaveVersion(context.Background(), arrow.Namespace, arrow))

			got, err := search.Search(context.Background(), db, tc.query)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSearch_PassesTheLimitOn(
	t *testing.T,
) {
	db := openStorage(t)
	for _, ns := range []domain.Namespace{"github.com/user/one@v1", "github.com/user/two@v1"} {
		require.NoError(t, db.SaveVersion(context.Background(), ns, domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Searchable"}}))
	}

	got, err := search.Search(context.Background(), db, models.SearchQuery{Text: "Searchable", Limit: 1})

	require.NoError(t, err)
	assert.Len(t, got, 1)
}

func TestSearch_StorageFails_ReturnsTheError(
	t *testing.T,
) {
	_, err := search.Search(context.Background(), closedStorage(t), models.SearchQuery{Text: "anything"})

	require.ErrorContains(t, err, "reader search: storage: search")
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
