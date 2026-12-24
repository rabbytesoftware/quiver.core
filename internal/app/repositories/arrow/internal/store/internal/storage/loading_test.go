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

func TestFindAll_CorruptData_Error(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/corrupt2@v1.0.0")

	err := s.Save(context.Background(), testViewModel(ns))
	require.NoError(t, err)

	corruptManifest(t, db, ns)

	_, err = s.FindAll(context.Background())
	require.ErrorContains(t, err, "unmarshal")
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
