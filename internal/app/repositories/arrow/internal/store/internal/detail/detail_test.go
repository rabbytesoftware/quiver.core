package detail_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/detail"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const bare = domain.Namespace("github.com/user/pkg")

func TestDetail_Get_Catalogued(
	t *testing.T,
) {
	preferred := domain.Arrow{Namespace: bare.WithRef("v1.0.0"), ArrowMeta: domain.ArrowMeta{Name: "One"}, UserInstalled: true}
	other := domain.Arrow{Namespace: bare.WithRef("v2.0.0"), ArrowMeta: domain.ArrowMeta{Name: "Two"}}
	checkedAt := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

	testCases := []struct {
		name string
		ns   domain.Namespace
		want models.ArrowDetailView
	}{
		{
			name: "no ref shows the preferred row",
			ns:   bare,
			want: models.ArrowDetailView{Metadata: preferred, State: domain.ArrowStateAbsent, LastVersionCheckAt: checkedAt},
		},
		{
			name: "a ref shows its row",
			ns:   other.Namespace,
			want: models.ArrowDetailView{Metadata: other, State: domain.ArrowStateAbsent, LastVersionCheckAt: time.Unix(0, 0).UTC()},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStorage(t)
			require.NoError(t, db.SaveVersion(context.Background(), preferred.Namespace, preferred))
			require.NoError(t, db.SaveVersion(context.Background(), other.Namespace, other))
			claimed, err := db.ClaimVersionCheck(context.Background(), preferred.Namespace, checkedAt, time.Hour)
			require.NoError(t, err)
			require.True(t, claimed)

			got, err := detail.New(db, nil, nil).Get(context.Background(), tc.ns)

			require.NoError(t, err)
			assert.Equal(t, tc.want, *got)
		})
	}
}

func TestDetail_Get_ParentWithoutVersions_ShowsItEmpty(
	t *testing.T,
) {
	db := openStorage(t)
	require.NoError(t, db.Save(context.Background(), storage.ViewModel{Namespace: bare}))

	got, err := detail.New(db, nil, nil).Get(context.Background(), bare)

	require.NoError(t, err)
	assert.Equal(t, models.ArrowDetailView{State: domain.ArrowStateAbsent}, *got)
}

func TestDetail_Get_NoRow_PreviewsWhatResolves(
	t *testing.T,
) {
	catalogued := domain.Arrow{Namespace: bare.WithRef("v1.0.0")}
	testCases := []struct {
		name string
		ns   domain.Namespace
	}{
		{name: "a repository nobody added", ns: "github.com/user/other@v1.0.0"},
		{name: "a ref the repository has no row at", ns: bare.WithRef("v2.0.0")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db := openStorage(t)
			require.NoError(t, db.SaveVersion(context.Background(), catalogued.Namespace, catalogued))

			got, err := detail.New(db, nil, resolving(domain.Resolved{}, nil)).Get(context.Background(), tc.ns)

			require.NoError(t, err)
			want := domain.Arrow{Namespace: tc.ns, ArrowMeta: domain.ArrowMeta{Name: "Live"}}
			assert.Equal(t, models.ArrowDetailView{Metadata: want, State: domain.ArrowStateAbsent}, *got)
		})
	}
}

func TestDetail_Get_Preview_ReportsTheSelectorKindAnAddWould(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		ref      string
		resolved domain.Resolved
		snapErr  error
		want     domain.SelectorKind
	}{
		{name: "rolling tag", ref: "nightly", want: domain.SelectorPointerChannel},
		{name: "exact tag", ref: "v1.2.0", want: domain.SelectorTagPin},
		{name: "glob", ref: "v1.*", want: domain.SelectorConstraint},
		{name: "remote unreadable", ref: "nightly", snapErr: errors.New("ls-remote failed"), want: domain.SelectorPin},
		{name: "selector naming nothing", ref: "no-such-ref", want: domain.SelectorPin},
		{name: "resolved at a commit already", ref: "nightly", resolved: domain.Resolved{Commit: "c1"}, want: domain.SelectorPin},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			m := &mocks.Manifold{
				SnapshotResult: domain.RefSnapshot{Tags: map[string]string{"v1.2.0": "c120", "nightly": "cnightly"}},
				SnapshotErr:    tc.snapErr,
			}

			got, err := detail.New(openStorage(t), m, resolving(tc.resolved, nil)).Get(context.Background(), bare.WithRef(tc.ref))

			require.NoError(t, err)
			assert.Equal(t, tc.want, got.Metadata.SelectorKind)
		})
	}
}

func TestDetail_Get_PreviewFails_ReturnsTheError(
	t *testing.T,
) {
	unresolved := errors.New("no manifest")

	_, err := detail.New(openStorage(t), nil, resolving(domain.Resolved{}, unresolved)).Get(context.Background(), bare)

	require.ErrorIs(t, err, unresolved)
}

func TestDetail_Get_StorageFails_ReturnsTheError(
	t *testing.T,
) {
	_, err := detail.New(closedStorage(t), nil, nil).Get(context.Background(), bare)

	require.ErrorContains(t, err, "reader get detail: storage:")
}

func resolving(
	resolved domain.Resolved,
	err error,
) func(context.Context, domain.Namespace) (*domain.Arrow, error) {
	return func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Live"}, Resolved: resolved}, err
	}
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
