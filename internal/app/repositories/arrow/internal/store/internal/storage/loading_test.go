package storage_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func corruptManifest(
	t *testing.T,
	db *gormdb.DB,
	ns domain.Namespace,
) {
	t.Helper()
	require.NoError(t, db.Exec(
		"UPDATE catalog_arrow_versions SET manifest = ? WHERE namespace = ?",
		[]byte("not valid json"),
		ns.BareNamespace().String(),
	).Error)
}

func TestFindByKey_CorruptData_Error(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/corrupt@v1.0.0")

	err := s.Save(context.Background(), testViewModel(ns))
	require.NoError(t, err)

	corruptManifest(t, db, ns)

	_, err = s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.ErrorContains(t, err, "unmarshal")
}

func TestFindAll_RowThatCannotBeDecoded_IsLeftOut(
	t *testing.T,
) {
	const (
		whole        = domain.Namespace("github.com/user/whole@v1.0.0")
		damaged      = domain.Namespace("github.com/user/damaged@v1.0.0")
		halfReadable = domain.Namespace("github.com/user/half@v1.0.0")
		halfDamaged  = domain.Namespace("github.com/user/half@v2.0.0")
	)
	ctx := context.Background()
	db, s := newTestStoreWithDB(t)
	for _, ns := range []domain.Namespace{whole, damaged, halfReadable, halfDamaged} {
		require.NoError(t, s.SaveVersion(ctx, ns, domain.Arrow{Namespace: ns}))
	}
	corruptManifest(t, db, damaged)
	require.NoError(t, db.Exec(`UPDATE catalog_arrow_versions SET manifest = '{' WHERE namespace = ? AND ref = ?`,
		halfDamaged.BareNamespace().String(), halfDamaged.Ref()).Error)

	views, err := s.FindAll(ctx)
	require.NoError(t, err)
	rows, err := s.FindRows(ctx)
	require.NoError(t, err)

	readable := []domain.Namespace{}
	for _, view := range views {
		require.Len(t, view.Versions, 1)
		readable = append(readable, view.Versions[0].Namespace)
	}
	assert.Equal(t, []domain.Namespace{halfReadable, whole}, readable)
	assert.ElementsMatch(t, []domain.Namespace{whole, damaged, halfReadable, halfDamaged}, rows)
}

func TestFindVersions_OnlyThoseThatCanBeDecoded(
	t *testing.T,
) {
	const (
		readable = domain.Namespace("github.com/user/half@v1.0.0")
		damaged  = domain.Namespace("github.com/user/half@v2.0.0")
	)
	db, s := newTestStoreWithDB(t)
	for _, ns := range []domain.Namespace{readable, damaged} {
		require.NoError(t, s.SaveVersion(t.Context(), ns, domain.Arrow{Namespace: ns}))
	}
	require.NoError(t, db.Exec(`UPDATE catalog_arrow_versions SET manifest = '{' WHERE ref = ?`, damaged.Ref()).Error)
	over, cancel := context.WithCancel(t.Context())
	cancel()

	found, err := s.FindVersions(t.Context(), damaged)
	_, overErr := s.FindVersions(over, damaged)

	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, readable, found[0].Namespace)
	assert.ErrorIs(t, overErr, context.Canceled)
}

func TestFindRows(
	t *testing.T,
) {
	ctx := context.Background()
	db, s := newTestStoreWithDB(t)
	bare := domain.Namespace("github.com/user/bare")
	require.NoError(t, s.SaveVersion(ctx, bare, domain.Arrow{Namespace: bare}))

	rows, err := s.FindRows(ctx)
	require.NoError(t, err)
	require.NoError(t, db.Exec(`DROP TABLE catalog_arrow_versions`).Error)
	_, lostErr := s.FindRows(ctx)

	assert.Equal(t, []domain.Namespace{bare}, rows)
	assert.ErrorContains(t, lostErr, "names of the rows")
}

func TestStorage_FindByKey_PrefersUserInstalledThenNewest(
	t *testing.T,
) {
	s := newTestStore(t)
	bare := domain.Namespace("github.com/user/chromium")

	older := testArrow(bare.WithRef("v1.0.0"))
	older.Name = "old"
	older.InstalledAt = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	newer := testArrow(bare.WithRef("v2.0.0"))
	newer.Name = "new"
	newer.InstalledAt = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	require.NoError(t, s.Save(context.Background(), storage.ViewModel{
		Namespace: bare,
		Versions: []storage.VersionRef{
			{Namespace: older.Namespace, Metadata: older},
			{Namespace: newer.Namespace, Metadata: newer},
		},
	}))

	found, err := s.FindByKey(context.Background(), bare.String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "new", found.Metadata.Name, "newest installed_at wins when neither is user-installed")

	older.UserInstalled = true
	require.NoError(t, s.Save(context.Background(), storage.ViewModel{
		Namespace: bare,
		Versions: []storage.VersionRef{
			{Namespace: older.Namespace, Metadata: older},
			{Namespace: newer.Namespace, Metadata: newer},
		},
	}))

	found, err = s.FindByKey(context.Background(), bare.String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "old", found.Metadata.Name, "user-installed outranks a newer install")
}

func TestStorage_FindByKey_LoadVersionsError(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")

	require.NoError(t, s.Save(context.Background(), richViewModel(ns)))
	require.NoError(t, db.Exec(`DROP TABLE catalog_arrow_versions`).Error)

	_, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.ErrorContains(t, err, "load versions")
}

func TestInstallStamp_RoundTripsThroughTheManifestBlob(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	arrow := testArrow(ns)
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Len(t, found.Versions, 1)
	assert.True(t, found.Versions[0].Metadata.InstalledAt.Equal(arrow.InstalledAt))
	assert.Equal(t, "v1.0.0", found.Versions[0].Namespace.Ref())
}

func TestLastUsedStamp_RoundTripsThroughTheManifestBlob(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	arrow := testArrow(ns)
	arrow.LastUsedAt = time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC)
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Len(t, found.Versions, 1)
	assert.True(t, found.Versions[0].Metadata.LastUsedAt.Equal(arrow.LastUsedAt))
}

func TestLastUsedStamp_NeverRunRoundTripsAsZero(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	arrow := testArrow(ns)
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Len(t, found.Versions, 1)
	assert.True(t, found.Versions[0].Metadata.LastUsedAt.IsZero())
}

func TestFindRepository_FindsEveryArrowOfItAndNoOther(
	t *testing.T,
) {
	s := newTestStore(t)
	for _, ns := range []domain.Namespace{
		"github.com/u/r@stable", "github.com/u/r@nightly", "github.com/u/r/tool@v1",
		"github.com/u/r-extra@v1", "github.com/u/r.io@v1", "github.com/u/r0@v1", "github.com/u/r_@v1", "github.com/u/rr/tool@v1",
	} {
		require.NoError(t, s.SaveVersion(context.Background(), ns, domain.Arrow{Namespace: ns}))
	}

	got, err := s.FindRepository(context.Background(), "github.com/u/r")
	none, noneErr := s.FindRepository(context.Background(), "github.com/u/unknown")

	require.NoError(t, err)
	assert.Equal(t, []domain.Arrow{
		{Namespace: "github.com/u/r@nightly"}, {Namespace: "github.com/u/r@stable"}, {Namespace: "github.com/u/r/tool@v1"},
	}, got)
	require.NoError(t, noneErr)
	assert.Empty(t, none)
}

func TestFindRepository_CorruptData_Error(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/corrupt3@v1.0.0")
	require.NoError(t, s.Save(context.Background(), testViewModel(ns)))
	corruptManifest(t, db, ns)

	_, err := s.FindRepository(context.Background(), ns.GetQUID())

	require.ErrorContains(t, err, "unmarshal")
}
