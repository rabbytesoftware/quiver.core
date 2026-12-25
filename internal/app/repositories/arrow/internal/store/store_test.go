package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func newTestReader(
	t *testing.T,
) store.Store {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	r, err := store.New(db, nil, nil)
	require.NoError(t, err)
	return r
}

func newTestReaderWithRawDB(
	t *testing.T,
) (store.Store, *gormdb.DB) {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	r, err := store.New(db, nil, nil)
	require.NoError(t, err)
	return r, db
}

func newTestReaderWithVaultManifold(
	t *testing.T,
	v vault.Vault,
	m *mocks.Manifold,
) store.Store {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	r, err := store.New(db, v, m)
	require.NoError(t, err)
	return r
}

func seedArrow(
	t *testing.T,
	r store.Store,
	arrow domain.Arrow,
) {
	t.Helper()
	require.NoError(t, r.Project(context.Background(), arrow))
}

func TestGetDetail_NotCatalogued_ExplicitRef_ResolvesLive(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/char2cs/crowbar@nightly")
	arrow := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Crowbar Nightly"}}
	v := &mocks.Vault{GetArrowFile: vault.ManifestFile{Content: []byte("raw")}}
	m := &mocks.Manifold{ParseArrowResult: arrow}

	r := newTestReaderWithVaultManifold(t, v, m)

	got, err := r.GetDetail(context.Background(), ns)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Crowbar Nightly", got.Metadata.Name)
	assert.Equal(t, ns, got.Metadata.Namespace)
	assert.Equal(t, domain.ArrowStateAbsent, got.State)
}

func TestGetDetail_NotCatalogued_Refless_FollowsTheDefaultChannel(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/char2cs/crowbar")
	m := &mocks.Manifold{
		SnapshotResult: domain.RefSnapshot{Branches: map[string]string{"develop": "d1"}, Head: "develop"},
		ResolveArrowAtCommitFn: func(_ context.Context, resolveNs domain.Namespace, _, commit string) (*domain.Arrow, []byte, string, error) {
			assert.Equal(t, "develop", resolveNs.Ref())
			assert.Equal(t, "d1", commit)
			return &domain.Arrow{Namespace: resolveNs, ArrowMeta: domain.ArrowMeta{Name: "Crowbar"}}, []byte("raw"), "ARROW.md", nil
		},
	}
	v := &mocks.Vault{GetArrowErr: vault.ErrNotCached}

	r := newTestReaderWithVaultManifold(t, v, m)

	got, err := r.GetDetail(context.Background(), ns)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Crowbar", got.Metadata.Name)
	assert.Equal(t, ns.WithRef("develop"), got.Metadata.Namespace)
	assert.Equal(t, domain.ArrowStateAbsent, got.State)
}

func TestGetDetail_NotCatalogued_ResolveNotFound_PropagatesNotFound(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/nobody/pkg@v1")
	m := &mocks.Manifold{
		ResolveArrowFunc: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, []byte, string, error) {
			return nil, nil, "", manifoldresolver.ErrNotFound
		},
	}
	v := &mocks.Vault{GetArrowErr: vault.ErrNotCached}

	r := newTestReaderWithVaultManifold(t, v, m)

	_, err := r.GetDetail(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestGetDetail_NotCatalogued_ResolveFetchFailed_PropagatesFetchFailed(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/nobody/pkg@v1")
	m := &mocks.Manifold{
		ResolveArrowFunc: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, []byte, string, error) {
			return nil, nil, "", manifoldresolver.ErrFetchFailed
		},
	}
	v := &mocks.Vault{GetArrowErr: vault.ErrNotCached}

	r := newTestReaderWithVaultManifold(t, v, m)

	_, err := r.GetDetail(context.Background(), ns)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrFetchFailed)
}

func TestGetDetail_CataloguedAtOtherRef_FallsBackToLiveResolve(
	t *testing.T,
) {
	catalogued := domain.Namespace("github.com/user/pkg@v1.0.0")
	requested := domain.Namespace("github.com/user/pkg@v2.0.0")
	arrow := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "V2"}}
	v := &mocks.Vault{GetArrowFile: vault.ManifestFile{Content: []byte("raw")}}
	m := &mocks.Manifold{ParseArrowResult: arrow}

	r := newTestReaderWithVaultManifold(t, v, m)
	seedArrow(t, r, domain.Arrow{Namespace: catalogued})

	got, err := r.GetDetail(context.Background(), requested)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "V2", got.Metadata.Name)
	assert.Equal(t, requested, got.Metadata.Namespace)
}

func TestGetDetail_CataloguedAtOtherRef_LiveResolveStillNotFound(
	t *testing.T,
) {
	catalogued := domain.Namespace("github.com/user/pkg@v1.0.0")
	requested := domain.Namespace("github.com/user/pkg@v2.0.0")
	m := &mocks.Manifold{
		ResolveArrowFunc: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, []byte, string, error) {
			return nil, nil, "", manifoldresolver.ErrNotFound
		},
	}
	v := &mocks.Vault{GetArrowErr: vault.ErrNotCached}

	r := newTestReaderWithVaultManifold(t, v, m)
	seedArrow(t, r, domain.Arrow{Namespace: catalogued})

	_, err := r.GetDetail(context.Background(), requested)
	require.Error(t, err)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestResolveManifest_Success(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	arrow := &domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Resolved"}}
	m := &mocks.Manifold{
		ParseArrowResult: arrow,
	}
	v := &mocks.Vault{
		GetArrowFile: vault.ManifestFile{Content: []byte("raw")},
	}

	r := newTestReaderWithVaultManifold(t, v, m)

	got, err := r.ResolveManifest(context.Background(), ns)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Resolved", got.Name)
}

func TestResolveManifest_ParseError(
	t *testing.T,
) {
	m := &mocks.Manifold{
		ParseArrowErr: errors.New("parse failed"),
	}
	v := &mocks.Vault{
		GetArrowFile: vault.ManifestFile{Content: []byte("raw")},
	}

	r := newTestReaderWithVaultManifold(t, v, m)

	_, err := r.ResolveManifest(context.Background(), domain.Namespace("github.com/user/pkg@v1"))
	require.Error(t, err)
}

func TestResolveManifest_BareNamespace_CataloguedArrow_ResolvesAtInstalledRef(
	t *testing.T,
) {
	installedNs := domain.Namespace("github.com/char2cs/crowbar@v1.2.0")
	bareNs := installedNs.BareNamespace()

	m := &mocks.Manifold{
		ResolveArrowFunc: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, []byte, string, error) {
			if ns.Ref() == "" {
				return nil, nil, "", errors.New("bare namespace resolved directly instead of via the catalogued ref")
			}
			return &domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Crowbar"}}, []byte("raw"), "ARROW.md", nil
		},
	}
	v := &mocks.Vault{GetArrowErr: vault.ErrNotCached}

	r := newTestReaderWithVaultManifold(t, v, m)
	seedArrow(t, r, domain.Arrow{Namespace: installedNs, ArrowMeta: domain.ArrowMeta{Name: "Crowbar"}})

	got, err := r.ResolveManifest(context.Background(), bareNs)
	require.NoError(t, err)
	assert.Equal(t, "Crowbar", got.Name)
}

func TestResolveManifest_BareNamespace_NotCatalogued_FollowsTheDefaultChannel(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/newpkg")
	m := &mocks.Manifold{
		SnapshotResult: domain.RefSnapshot{Tags: map[string]string{"v3.0.0": "c3"}},
		ResolveArrowAtCommitFn: func(_ context.Context, resolveNs domain.Namespace, _, commit string) (*domain.Arrow, []byte, string, error) {
			assert.Equal(t, "c3", commit)
			return &domain.Arrow{Namespace: resolveNs, ArrowMeta: domain.ArrowMeta{Name: "New"}}, []byte("raw"), "ARROW.md", nil
		},
	}
	v := &mocks.Vault{GetArrowErr: vault.ErrNotCached}

	r := newTestReaderWithVaultManifold(t, v, m)
	got, err := r.ResolveManifest(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, "New", got.Name)
}

func TestResolveManifest_ExplicitRef_Unchanged(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	arrow := &domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Pinned"}}
	v := &mocks.Vault{GetArrowFile: vault.ManifestFile{Content: []byte("raw")}}
	m := &mocks.Manifold{ParseArrowResult: arrow}

	r := newTestReaderWithVaultManifold(t, v, m)
	got, err := r.ResolveManifest(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, "Pinned", got.Name)
}

func TestResolveManifest_ExplicitRef_StampsNamespace(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	arrow := &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Pinned"}}
	v := &mocks.Vault{GetArrowFile: vault.ManifestFile{Content: []byte("raw")}}
	m := &mocks.Manifold{ParseArrowResult: arrow}

	r := newTestReaderWithVaultManifold(t, v, m)
	got, err := r.ResolveManifest(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, ns, got.Namespace, "a parsed manifest names no version of its own")
}

func TestResolveManifest_BareNamespace_CataloguedArrow_StampsInstalledRef(
	t *testing.T,
) {
	installedNs := domain.Namespace("github.com/char2cs/crowbar@v1.2.0")
	bareNs := installedNs.BareNamespace()

	m := &mocks.Manifold{
		ResolveArrowFunc: func(_ context.Context, _ domain.Namespace) (*domain.Arrow, []byte, string, error) {
			return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Crowbar"}}, []byte("raw"), "ARROW.md", nil
		},
	}
	v := &mocks.Vault{GetArrowErr: vault.ErrNotCached}

	r := newTestReaderWithVaultManifold(t, v, m)
	seedArrow(t, r, domain.Arrow{Namespace: installedNs, ArrowMeta: domain.ArrowMeta{Name: "Crowbar"}})

	got, err := r.ResolveManifest(context.Background(), bareNs)
	require.NoError(t, err)
	assert.Equal(t, installedNs, got.Namespace)
}

func TestResolveManifest_BareNamespace_NotCatalogued_StampsTheChannelIdentity(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/newpkg")
	m := &mocks.Manifold{
		SnapshotResult: domain.RefSnapshot{Tags: map[string]string{"v3.0.0": "c3"}},
		ResolveArrowAtCommitFn: func(_ context.Context, resolveNs domain.Namespace, _, commit string) (*domain.Arrow, []byte, string, error) {
			assert.Equal(t, "c3", commit)
			return &domain.Arrow{Namespace: resolveNs, ArrowMeta: domain.ArrowMeta{Name: "New"}}, []byte("raw"), "ARROW.md", nil
		},
	}
	v := &mocks.Vault{GetArrowErr: vault.ErrNotCached}

	r := newTestReaderWithVaultManifold(t, v, m)
	got, err := r.ResolveManifest(context.Background(), ns)
	require.NoError(t, err)
	assert.Equal(t, ns.WithRef("stable"), got.Namespace)
	assert.Equal(t, domain.Resolved{Ref: "v3.0.0", Commit: "c3", Fingerprint: "c3"}, got.Resolved)
}

func TestResolveManifest_BareNamespace_DBError(
	t *testing.T,
) {
	r, db := newTestReaderWithRawDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = r.ResolveManifest(context.Background(), domain.Namespace("github.com/user/pkg"))
	require.Error(t, err)
}

func TestNew_StorageError(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = store.New(db, nil, nil)
	require.Error(t, err)
}

func TestSearch_MatchesSeededArrow(
	t *testing.T,
) {
	r := newTestReader(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	seedArrow(t, r, domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{Name: "Searchable Pkg"},
	})

	got, err := r.Search(context.Background(), models.SearchQuery{Text: "Searchable"})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, ns.BareNamespace(), got[0].Namespace)
	assert.Equal(t, "Searchable Pkg", got[0].Metadata.Name)
	assert.Equal(t, []string{"v1.0.0"}, got[0].Refs)
	assert.Equal(t, models.ProvenanceDependency, got[0].Provenance)
}

func TestProjectForget_RemovesTheVersion(
	t *testing.T,
) {
	r := newTestReader(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	arrow := domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Pkg"}}

	require.NoError(t, r.Project(context.Background(), arrow))
	require.NoError(t, r.ProjectForget(context.Background(), arrow))

	_, err := r.Get(context.Background(), ns)
	assert.ErrorIs(t, err, apperrors.ErrNotFound)
}

func newTestReaderWithClock(
	t *testing.T,
	clock func() time.Time,
) store.Store {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	r, err := store.NewWithClock(db, nil, nil, clock)
	require.NoError(t, err)
	return r
}

func fixedClock(
	at time.Time,
) func() time.Time {
	return func() time.Time { return at }
}

func TestNeedsVersionCheck_RecentlyClaimed_ReturnsFalseOnSecondCall(
	t *testing.T,
) {
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	r := newTestReaderWithClock(t, fixedClock(now))
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	seedArrow(t, r, domain.Arrow{Namespace: ns})

	first, err := r.NeedsVersionCheck(context.Background(), ns, time.Time{})
	require.NoError(t, err)
	require.True(t, first)

	detail, err := r.GetDetail(context.Background(), ns)
	require.NoError(t, err)

	second, err := r.NeedsVersionCheck(context.Background(), ns, detail.LastVersionCheckAt)
	require.NoError(t, err)
	assert.False(t, second, "a stamp the first claim just wrote is not yet stale")
}

func TestCommitRow_ReadsInAnyCase(
	t *testing.T,
) {
	identity := domain.Namespace("github.com/user/pkg@abcdef1")
	upper := domain.Namespace("github.com/user/pkg@ABCDEF1")
	testCases := []struct {
		name string
		read func(store.Store) (*domain.Arrow, error)
	}{
		{name: "get", read: func(r store.Store) (*domain.Arrow, error) { return r.Get(context.Background(), upper) }},
		{name: "get manifest", read: func(r store.Store) (*domain.Arrow, error) { return r.GetManifest(context.Background(), upper) }},
		{name: "resolve manifest", read: func(r store.Store) (*domain.Arrow, error) {
			return r.ResolveManifest(context.Background(), upper)
		}},
		{name: "get detail", read: func(r store.Store) (*domain.Arrow, error) {
			view, err := r.GetDetail(context.Background(), upper)
			if err != nil {
				return nil, err
			}
			return &view.Metadata, nil
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestReader(t)
			seedArrow(t, r, domain.Arrow{Namespace: identity, ArrowMeta: domain.ArrowMeta{Name: "Pinned commit"}, SelectorKind: domain.SelectorCommit})

			got, err := tc.read(r)

			require.NoError(t, err)
			assert.Equal(t, "Pinned commit", got.Name)
			assert.Equal(t, identity, got.Namespace)
		})
	}
}

func TestStore_ListsAndNamesWhatItProjected(
	t *testing.T,
) {
	r := newTestReader(t)
	arrow := domain.Arrow{Namespace: "github.com/user/pkg@v1.0.0", ArrowMeta: domain.ArrowMeta{Name: "Pkg"}, UserInstalled: true}
	seedArrow(t, r, arrow)
	yes := true

	views, err := r.List(context.Background(), &yes)
	require.NoError(t, err)
	assert.Equal(t, []models.ArrowView{{
		Namespace: "github.com/user/pkg",
		Metadata:  arrow,
		Versions:  []models.VersionView{{Namespace: arrow.Namespace, Metadata: arrow, State: domain.ArrowStateAbsent}},
	}}, views)

	identity, err := r.ResolveCatalogued(context.Background(), "github.com/user/pkg")
	require.NoError(t, err)
	assert.Equal(t, arrow.Namespace, identity)
}

func TestGetDetail_UncataloguedPreview_ClassifiesThroughTheManifold(
	t *testing.T,
) {
	v := &mocks.Vault{GetArrowFile: vault.ManifestFile{Content: []byte("raw")}}
	m := &mocks.Manifold{
		ParseArrowResult: &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "crowbar"}},
		SnapshotResult:   selectorSnapshot(),
	}

	got, err := newTestReaderWithVaultManifold(t, v, m).GetDetail(context.Background(), selectorBare.WithRef("nightly"))

	require.NoError(t, err)
	assert.Equal(t, domain.SelectorPointerChannel, got.Metadata.SelectorKind)
}

func TestListRepository_IsEveryArrowOfTheRepositoryNamed(
	t *testing.T,
) {
	r := newTestReader(t)
	for _, ns := range []domain.Namespace{"github.com/u/r@stable", "github.com/u/r/tool@v1", "github.com/u/other@v1"} {
		seedArrow(t, r, domain.Arrow{Namespace: ns})
	}

	rows, err := r.ListRepository(context.Background(), "github.com/u/r/tool@v1")

	require.NoError(t, err)
	assert.Equal(t, []domain.Arrow{{Namespace: "github.com/u/r@stable"}, {Namespace: "github.com/u/r/tool@v1"}}, rows)
}

func TestListRepository_SaysWhenItCannotBeRead(
	t *testing.T,
) {
	r, db := newTestReaderWithRawDB(t)
	raw, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, raw.Close())

	_, err = r.ListRepository(context.Background(), "github.com/u/r")

	require.Error(t, err)
}

type rawFilesOf struct {
	manifold.Manifold
}

func headManifold() *mocks.Manifold {
	head := func() *domain.Arrow { return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Head"}} }
	return &mocks.Manifold{
		SnapshotResult:   domain.RefSnapshot{Tags: map[string]string{"v1.2.0": "c1", "v1.3.0": "c2"}},
		ParseArrowResult: head(),
		ResolveArrowFunc: func(
			context.Context,
			domain.Namespace,
		) (*domain.Arrow, []byte, string, error) {
			return head(), []byte("head"), "ARROW.md", nil
		},
		ResolveArrowAtCommitFn: func(
			context.Context,
			domain.Namespace,
			string,
			string,
		) (*domain.Arrow, []byte, string, error) {
			return head(), []byte("head"), "ARROW.md", nil
		},
	}
}

func (r rawFilesOf) ResolveFoundArrow(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, []byte, string, error) {
	return r.ResolveArrow(ctx, ns)
}

func storeOver(
	t *testing.T,
	m manifold.Manifold,
) store.Store {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	s, err := store.New(db, &mocks.Vault{GetArrowErr: vault.ErrNotCached}, m)
	require.NoError(t, err)
	t.Cleanup(s.Stop)
	return s
}

func TestResolveFoundManifest(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		selector string
		want     string
	}{
		{name: "the default channel", want: "release v2.0.0"},
		{name: "a constraint", selector: "v1.*", want: "release v1.3.0"},
		{name: "a release", selector: "v1.2.0", want: "release v1.2.0"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			s := storeOver(t, rawFilesOf{Manifold: cloneOnlyHost().Manifold()})

			arrow, err := s.ResolveFoundManifest(context.Background(), cloneOnlyBare.WithRef(tc.selector))

			require.NoError(t, err)
			assert.Equal(t, tc.want, arrow.Name)
		})
	}
}

func TestResolveFoundManifest_NeverClones(
	t *testing.T,
) {
	for _, selector := range []string{"", "v1.*", "v1.2.0"} {
		t.Run("at "+selector, func(
			t *testing.T,
		) {
			host := cloneOnlyHost()

			_, err := storeOver(t, host.Manifold()).ResolveFoundManifest(context.Background(), cloneOnlyBare.WithRef(selector))

			require.ErrorIs(t, err, apperrors.ErrFetchFailed)
			assert.Empty(t, host.Requests())
		})
	}
}

func TestResolveFoundManifest_WithoutAHost(
	t *testing.T,
) {
	_, err := storeOver(t, nil).ResolveFoundManifest(context.Background(), cloneOnlyBare.WithRef("v1.2.0"))

	assert.Error(t, err)
}

func TestResolveManifest_BareUncatalogued_SnapshotFails_ReturnsFetchFailed(
	t *testing.T,
) {
	m := headManifold()
	m.SnapshotErr = manifoldresolver.ErrFetchFailed
	r := newTestReaderWithVaultManifold(t, &mocks.Vault{GetArrowErr: vault.ErrNotCached}, m)

	_, err := r.ResolveManifest(context.Background(), "github.com/user/tool")

	require.ErrorIs(t, err, apperrors.ErrFetchFailed)
}

func TestResolveManifest_CataloguedIdentity_ServesTheRow(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		ns    domain.Namespace
		vault *mocks.Vault
	}{
		{name: "expired cache", ns: "github.com/user/tool@stable", vault: &mocks.Vault{GetArrowErr: vault.ErrStale, GetArrowFile: vault.ManifestFile{Content: []byte("old")}}},
		{name: "confirmed absent marker", ns: "github.com/user/tool@stable", vault: &mocks.Vault{GetArrowErr: vault.ErrConfirmedAbsent}},
		{name: "not cached", ns: "github.com/user/tool@stable", vault: &mocks.Vault{GetArrowErr: vault.ErrNotCached}},
		{name: "bare namespace", ns: "github.com/user/tool", vault: &mocks.Vault{GetArrowErr: vault.ErrStale, GetArrowFile: vault.ManifestFile{Content: []byte("old")}}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			identity := domain.Namespace("github.com/user/tool@stable")
			r := newTestReaderWithVaultManifold(t, tc.vault, headManifold())
			seedArrow(t, r, domain.Arrow{
				Namespace:    identity,
				ArrowMeta:    domain.ArrowMeta{Name: "Installed"},
				Readme:       "installed readme",
				SelectorKind: domain.SelectorChannel,
				Resolved:     domain.Resolved{Ref: "v1.2.0", Commit: "c1", Fingerprint: "c1"},
			})

			got, err := r.ResolveManifest(context.Background(), tc.ns)

			require.NoError(t, err)
			assert.Equal(t, "Installed", got.Name)
			assert.Equal(t, "installed readme", got.Readme)
			assert.Equal(t, identity, got.Namespace)
			assert.Zero(t, tc.vault.PutArrowCalls, "the installed manifest's cache is never overwritten by a read")
		})
	}
}

func TestResolveManifest_UncataloguedIdentity_PreviewsThroughTheVault(
	t *testing.T,
) {
	inner := &mocks.Vault{GetArrowErr: vault.ErrStale, GetArrowFile: vault.ManifestFile{Content: []byte("old")}}
	v := newSignalVault(inner)
	r := newTestReaderWithVaultManifold(t, v, headManifold())
	seedArrow(t, r, domain.Arrow{Namespace: "github.com/user/tool@v1.*", ArrowMeta: domain.ArrowMeta{Name: "Other row"}})

	got, err := r.ResolveManifest(context.Background(), "github.com/user/tool@stable")

	require.NoError(t, err)
	assert.Equal(t, "Head", got.Name)
	v.awaitPut(t)
	assert.Equal(t, 1, inner.PutArrowCalls)
}
