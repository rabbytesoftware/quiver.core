package catalogued_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/catalogued"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const bare = domain.Namespace("github.com/user/crowbar")

func rows() []domain.Arrow {
	return []domain.Arrow{
		{Namespace: bare.WithRef("stable"), ArrowMeta: domain.ArrowMeta{Name: "Stable"}, UserInstalled: true},
		{Namespace: bare.WithRef("v1.*"), ArrowMeta: domain.ArrowMeta{Name: "Constraint"}},
		{Namespace: bare.WithRef("abcdef1"), ArrowMeta: domain.ArrowMeta{Name: "Commit"}, SelectorKind: domain.SelectorCommit},
		{Namespace: bare.WithRef("fedcba9"), ArrowMeta: domain.ArrowMeta{Name: "Pin"}, SelectorKind: domain.SelectorPin},
	}
}

func TestCatalogued_AnswersFromTheRowTheNamespaceNames(
	t *testing.T,
) {
	stored := rows()
	testCases := []struct {
		name string
		ns   domain.Namespace
		want domain.Arrow
	}{
		{name: "the row the user installed", ns: bare.WithRef("stable"), want: stored[0]},
		{name: "another row of the repository", ns: bare.WithRef("v1.*"), want: stored[1]},
		{name: "no ref names the preferred row", ns: bare, want: stored[0]},
		{name: "a commit in any case", ns: bare.WithRef("ABCDEF1"), want: stored[2]},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStorage(t)
			seed(t, db, stored...)

			row, err := catalogued.Get(context.Background(), db, tc.ns)
			require.NoError(t, err)
			assert.Equal(t, tc.want, *row)

			row, found, err := catalogued.Find(context.Background(), db, tc.ns)
			require.NoError(t, err)
			assert.True(t, found)
			assert.Equal(t, tc.want, *row)

			row, err = catalogued.Manifest(context.Background(), db, tc.ns)
			require.NoError(t, err)
			assert.Equal(t, tc.want, *row)

			identity, err := catalogued.Identity(context.Background(), db, tc.ns)
			require.NoError(t, err)
			assert.Equal(t, tc.want.Namespace, identity)
		})
	}
}

func TestCatalogued_NoRow_IsNotFound(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ns   domain.Namespace
	}{
		{name: "a ref the repository has no row at", ns: bare.WithRef("nightly")},
		{name: "a pin in another case", ns: bare.WithRef("FEDCBA9")},
		{name: "a repository nobody added", ns: "github.com/nobody/pkg"},
		{name: "a ref of a repository nobody added", ns: "github.com/nobody/pkg@v1"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStorage(t)
			seed(t, db, rows()...)

			_, err := catalogued.Get(context.Background(), db, tc.ns)
			require.ErrorIs(t, err, apperrors.ErrNotFound)

			_, found, err := catalogued.Find(context.Background(), db, tc.ns)
			require.NoError(t, err)
			assert.False(t, found)

			_, err = catalogued.Manifest(context.Background(), db, tc.ns)
			require.ErrorIs(t, err, apperrors.ErrNotFound)

			_, err = catalogued.Identity(context.Background(), db, tc.ns)
			require.ErrorIs(t, err, apperrors.ErrNotFound)
		})
	}
}

func TestCatalogued_ParentWithoutVersions(
	t *testing.T,
) {
	db := openStorage(t)
	require.NoError(t, db.Save(context.Background(), storage.ViewModel{Namespace: bare}))

	_, err := catalogued.Get(context.Background(), db, bare)
	require.ErrorIs(t, err, apperrors.ErrNotFound)

	_, err = catalogued.Identity(context.Background(), db, bare)
	require.ErrorIs(t, err, apperrors.ErrNotFound)

	manifest, err := catalogued.Manifest(context.Background(), db, bare)
	require.NoError(t, err)
	assert.Equal(t, domain.Arrow{}, *manifest)
}

func TestCatalogued_StorageFails_ReturnsTheError(
	t *testing.T,
) {
	db := closedStorage(t)

	_, err := catalogued.Get(context.Background(), db, bare)
	require.ErrorContains(t, err, "reader get: storage:")

	_, _, err = catalogued.Find(context.Background(), db, bare)
	require.ErrorContains(t, err, "storage:")

	_, err = catalogued.Manifest(context.Background(), db, bare)
	require.ErrorContains(t, err, "reader get manifest: storage:")

	_, err = catalogued.Identity(context.Background(), db, bare)
	require.ErrorContains(t, err, "reader resolve catalogued: storage:")

	_, err = catalogued.Versions(context.Background(), db, bare)
	require.ErrorContains(t, err, "reader versions of github.com/user/crowbar: storage:")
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

func TestVersions(
	t *testing.T,
) {
	db := openStorage(t)
	beside := domain.Arrow{Namespace: bare + "/tool@stable"}
	seed(t, db, append(rows(), beside)...)
	testCases := []struct {
		name string
		ns   domain.Namespace
		want []domain.Arrow
	}{
		{name: "every row of the arrow", ns: bare, want: rows()},
		{name: "whatever the version named", ns: bare.WithRef("v9"), want: rows()},
		{name: "an arrow beside it", ns: bare + "/tool", want: []domain.Arrow{beside}},
		{name: "an arrow that is not there", ns: "github.com/user/other"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := catalogued.Versions(t.Context(), db, tc.ns)

			require.NoError(t, err)
			assert.ElementsMatch(t, tc.want, got)
		})
	}
}
