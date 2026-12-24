package storage_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func openTestDB(
	t *testing.T,
	dsn string,
) *gormdb.DB {
	t.Helper()
	db, err := adapterSQLite.OpenDB(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = adapterSQLite.CloseDB(db) })
	return db
}

func newTestDB(
	t *testing.T,
) *gormdb.DB {
	t.Helper()
	return openTestDB(t, filepath.Join(t.TempDir(), "store.db"))
}

func newTestStoreWithDB(
	t *testing.T,
) (*gormdb.DB, storage.Store) {
	t.Helper()
	db := newTestDB(t)
	s, err := storage.New(db)
	require.NoError(t, err)
	return db, s
}

func newTestStore(
	t *testing.T,
) storage.Store {
	t.Helper()
	_, s := newTestStoreWithDB(t)
	return s
}

func testArrow(
	ns domain.Namespace,
) domain.Arrow {
	return domain.Arrow{
		Namespace: ns,
		ArrowMeta: domain.ArrowMeta{
			Name:        "Chromium",
			Description: "A fast web browser",
			License:     "BSD-3-Clause",
			URL:         "https://example.test/chromium",
			Tags:        []string{"browser", "web"},
			Media:       domain.ArrowMedia{Icon: "icon.png", Banner: "banner.png"},
		},
		Targets: map[domain.OS]domain.Target{
			domain.OSLinuxAMD64:  {},
			domain.OSDarwinARM64: {},
		},
		SelectorKind: domain.SelectorConstraint,
		InstalledAt:  time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC),
	}
}

func richViewModel(
	ns domain.Namespace,
) storage.ViewModel {
	arrow := testArrow(ns)
	return storage.ViewModel{
		Namespace: ns.BareNamespace(),
		Metadata:  arrow,
		Versions:  []storage.VersionRef{{Namespace: ns, Metadata: arrow}},
	}
}

func countRows(
	t *testing.T,
	db *gormdb.DB,
	table string,
) int64 {
	t.Helper()
	var n int64
	require.NoError(t, db.Raw(`SELECT count(*) FROM `+table).Scan(&n).Error)
	return n
}

func testViewModel(
	ns domain.Namespace,
) storage.ViewModel {
	return storage.ViewModel{
		Namespace: ns.BareNamespace(),
		Metadata:  domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Test"}},
		Versions: []storage.VersionRef{
			{
				Namespace: ns,
				Metadata:  domain.Arrow{Namespace: ns, ArrowMeta: domain.ArrowMeta{Name: "Test"}},
			},
		},
	}
}

func TestSave_AndFindByKey(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	vm := testViewModel(ns)

	err := s.Save(context.Background(), vm)
	require.NoError(t, err)

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "Test", found.Metadata.Name)
}

func TestFindByKey_NotFound(
	t *testing.T,
) {
	s := newTestStore(t)

	found, err := s.FindByKey(context.Background(), "github.com/nobody/pkg")
	require.NoError(t, err)
	assert.Nil(t, found)
}

func TestSave_Upsert(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	vm := testViewModel(ns)

	err := s.Save(context.Background(), vm)
	require.NoError(t, err)

	vm.Metadata.Name = "Updated"
	vm.Versions[0].Metadata.Name = "Updated"
	err = s.Save(context.Background(), vm)
	require.NoError(t, err)

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "Updated", found.Metadata.Name)
}

func TestFindAll_Empty(
	t *testing.T,
) {
	s := newTestStore(t)

	all, err := s.FindAll(context.Background())
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestFindAll_MultipleItems(
	t *testing.T,
) {
	s := newTestStore(t)
	ns1 := domain.Namespace("github.com/user/pkg1@v1.0.0")
	ns2 := domain.Namespace("github.com/user/pkg2@v1.0.0")

	err := s.Save(context.Background(), testViewModel(ns1))
	require.NoError(t, err)
	err = s.Save(context.Background(), testViewModel(ns2))
	require.NoError(t, err)

	all, err := s.FindAll(context.Background())
	require.NoError(t, err)
	assert.Len(t, all, 2)
}

func TestNew_DBClosed_Error(
	t *testing.T,
) {
	db := newTestDB(t)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = storage.New(db)
	require.Error(t, err)
}

func TestFindByKey_DBClosed_Error(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = s.FindByKey(context.Background(), "github.com/user/pkg")
	require.Error(t, err)
}

func TestFindAll_DBClosed_Error(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = s.FindAll(context.Background())
	require.Error(t, err)
}

func TestStorage_SaveAndFindByKey_RoundTrips(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")
	vm := richViewModel(ns)

	require.NoError(t, s.Save(context.Background(), vm))

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)

	assert.Equal(t, ns.BareNamespace(), found.Namespace)
	assert.Equal(t, "Chromium", found.Metadata.Name)
	assert.Equal(t, "A fast web browser", found.Metadata.Description)
	assert.Equal(t, "BSD-3-Clause", found.Metadata.License)
	assert.Equal(t, "https://example.test/chromium", found.Metadata.URL)
	assert.Equal(t, []string{"browser", "web"}, found.Metadata.Tags)
	assert.Equal(t, "icon.png", found.Metadata.Media.Icon)
	assert.Equal(t, "banner.png", found.Metadata.Media.Banner)
	assert.Equal(t, domain.SelectorConstraint, found.Metadata.SelectorKind)
	assert.True(t, found.Metadata.InstalledAt.Equal(vm.Metadata.InstalledAt))
	assert.Len(t, found.Metadata.Targets, 2)

	require.Len(t, found.Versions, 1)
	assert.Equal(t, ns, found.Versions[0].Namespace)
	assert.Equal(t, "Chromium", found.Versions[0].Metadata.Name)
}

func TestStorage_FindByKey_UnknownReturnsNilNilNotError(
	t *testing.T,
) {
	s := newTestStore(t)

	found, err := s.FindByKey(context.Background(), "github.com/nobody/nothing")
	require.NoError(t, err)
	assert.Nil(t, found)
}

func TestStorage_FindAll_ReturnsEverySaved(
	t *testing.T,
) {
	s := newTestStore(t)
	first := domain.Namespace("github.com/user/alpha@v1.0.0")
	second := domain.Namespace("github.com/user/beta@v1.0.0")

	require.NoError(t, s.Save(context.Background(), richViewModel(first)))
	require.NoError(t, s.Save(context.Background(), richViewModel(second)))

	all, err := s.FindAll(context.Background())
	require.NoError(t, err)
	require.Len(t, all, 2)

	assert.Equal(t, first.BareNamespace(), all[0].Namespace)
	assert.Equal(t, second.BareNamespace(), all[1].Namespace)
	assert.Len(t, all[0].Versions, 1)
	assert.Equal(t, "Chromium", all[1].Metadata.Name)
}

func TestStorage_ClaimVersionCheck_NoRowReturnsFalseNotError(
	t *testing.T,
) {
	s := newTestStore(t)

	claimed, err := s.ClaimVersionCheck(
		context.Background(),
		domain.Namespace("github.com/user/nonexistent@v1.0.0"),
		time.Now(),
		time.Hour,
	)
	require.NoError(t, err)
	assert.False(t, claimed)
}

func TestStorage_ClaimVersionCheck_RecentCheckReturnsFalse(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")
	require.NoError(t, s.SaveVersion(context.Background(), ns, testArrow(ns)))

	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Exec(
		`UPDATE catalog_arrow_versions SET last_version_check_at = ? WHERE namespace = ? AND ref = ?`,
		now.Add(-time.Minute).Unix(), ns.BareNamespace().String(), ns.Ref(),
	).Error)

	claimed, err := s.ClaimVersionCheck(context.Background(), ns, now, time.Hour)
	require.NoError(t, err)
	assert.False(t, claimed)

	var got int64
	require.NoError(t, db.Raw(
		`SELECT last_version_check_at FROM catalog_arrow_versions WHERE namespace = ? AND ref = ?`,
		ns.BareNamespace().String(), ns.Ref(),
	).Scan(&got).Error)
	assert.Equal(t, now.Add(-time.Minute).Unix(), got, "an unclaimed check must not touch the timestamp")
}

func TestStorage_ClaimVersionCheck_StaleCheckClaimsAndStamps(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")
	require.NoError(t, s.SaveVersion(context.Background(), ns, testArrow(ns)))

	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, db.Exec(
		`UPDATE catalog_arrow_versions SET last_version_check_at = ? WHERE namespace = ? AND ref = ?`,
		now.Add(-2*time.Hour).Unix(), ns.BareNamespace().String(), ns.Ref(),
	).Error)

	claimed, err := s.ClaimVersionCheck(context.Background(), ns, now, time.Hour)
	require.NoError(t, err)
	assert.True(t, claimed)

	var got int64
	require.NoError(t, db.Raw(
		`SELECT last_version_check_at FROM catalog_arrow_versions WHERE namespace = ? AND ref = ?`,
		ns.BareNamespace().String(), ns.Ref(),
	).Scan(&got).Error)
	assert.Equal(t, now.Unix(), got)
}

func TestStorage_ClaimVersionCheck_NeverCheckedIsEligible(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")
	require.NoError(t, s.SaveVersion(context.Background(), ns, testArrow(ns)))

	claimed, err := s.ClaimVersionCheck(context.Background(), ns, time.Now(), time.Hour)
	require.NoError(t, err)
	assert.True(t, claimed)
}

func TestStorage_ClaimVersionCheck_SecondClaimWithinTheTTLLoses(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")
	require.NoError(t, s.SaveVersion(context.Background(), ns, testArrow(ns)))

	now := time.Now()
	first, err := s.ClaimVersionCheck(context.Background(), ns, now, time.Hour)
	require.NoError(t, err)
	second, err := s.ClaimVersionCheck(context.Background(), ns, now, time.Hour)
	require.NoError(t, err)

	assert.True(t, first)
	assert.False(t, second, "the first claim already stamped the row")
}

func TestStorage_ClaimVersionCheck_SQLFailure(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	require.NoError(t, db.Exec(`DROP TABLE catalog_arrow_versions`).Error)

	_, err := s.ClaimVersionCheck(
		context.Background(),
		domain.Namespace("github.com/user/pkg@v1.0.0"),
		time.Now(),
		time.Hour,
	)
	assert.Error(t, err)
}
