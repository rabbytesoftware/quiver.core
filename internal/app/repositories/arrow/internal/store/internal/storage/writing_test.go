package storage_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestStorage_Save_TwoRefsProduceOneParentAndTwoVersionRows(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	bare := domain.Namespace("github.com/user/chromium")
	v1 := bare.WithRef("v1.0.0")
	v2 := bare.WithRef("v2.0.0")

	require.NoError(t, s.Save(context.Background(), storage.ViewModel{
		Namespace: bare,
		Versions: []storage.VersionRef{
			{Namespace: v1, Metadata: testArrow(v1)},
			{Namespace: v2, Metadata: testArrow(v2)},
		},
	}))

	assert.Equal(t, int64(1), countRows(t, db, "catalog_arrows"))
	assert.Equal(t, int64(2), countRows(t, db, "catalog_arrow_versions"))
	assert.Equal(t, int64(2), countRows(t, db, "catalog_arrow_tags"))
	assert.Equal(t, int64(4), countRows(t, db, "catalog_arrow_os"))
	assert.Equal(t, int64(1), countRows(t, db, "catalog_arrows_fts"))

	found, err := s.FindByKey(context.Background(), bare.String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Len(t, found.Versions, 2)
}

func TestStorage_Save_IsIdempotent(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")

	for range 3 {
		require.NoError(t, s.Save(context.Background(), richViewModel(ns)))
	}

	assert.Equal(t, int64(1), countRows(t, db, "catalog_arrows"))
	assert.Equal(t, int64(1), countRows(t, db, "catalog_arrow_versions"))
	assert.Equal(t, int64(2), countRows(t, db, "catalog_arrow_tags"))
	assert.Equal(t, int64(2), countRows(t, db, "catalog_arrow_os"))
	assert.Equal(t, int64(1), countRows(t, db, "catalog_arrows_fts"))
}

func TestStorage_Save_DroppedVersionIsRemoved(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	bare := domain.Namespace("github.com/user/chromium")
	v1 := bare.WithRef("v1.0.0")
	v2 := bare.WithRef("v2.0.0")

	require.NoError(t, s.Save(context.Background(), storage.ViewModel{
		Namespace: bare,
		Versions: []storage.VersionRef{
			{Namespace: v1, Metadata: testArrow(v1)},
			{Namespace: v2, Metadata: testArrow(v2)},
		},
	}))

	require.NoError(t, s.Save(context.Background(), storage.ViewModel{
		Namespace: bare,
		Versions:  []storage.VersionRef{{Namespace: v2, Metadata: testArrow(v2)}},
	}))

	assert.Equal(t, int64(1), countRows(t, db, "catalog_arrow_versions"))
	assert.Equal(t, int64(2), countRows(t, db, "catalog_arrow_os"))
}

func TestStorage_Save_ReflessNamespaceUsesEmptyRef(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	bare := domain.Namespace("github.com/user/refless")

	require.NoError(t, s.Save(context.Background(), storage.ViewModel{
		Namespace: bare,
		Versions:  []storage.VersionRef{{Namespace: bare, Metadata: testArrow(bare)}},
	}))

	var refs []string
	require.NoError(t, db.Raw(`SELECT ref FROM catalog_arrow_versions`).Scan(&refs).Error)
	assert.Equal(t, []string{""}, refs)

	found, err := s.FindByKey(context.Background(), bare.String())
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Len(t, found.Versions, 1)
	assert.Equal(t, bare, found.Versions[0].Namespace)
}

func TestStorage_Save_MarshalError(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/broken@v1.0.0")

	arrow := testArrow(ns)
	arrow.Targets = map[domain.OS]domain.Target{
		domain.OSLinuxAMD64: {
			Lifecycle: domain.TargetLifecycle{Install: step.StepList{unmarshalableStep{}}},
		},
	}

	err := s.Save(context.Background(), storage.ViewModel{
		Namespace: ns.BareNamespace(),
		Versions:  []storage.VersionRef{{Namespace: ns, Metadata: arrow}},
	})
	require.ErrorContains(t, err, "storage: marshal manifest")
}

type unmarshalableStep struct{}

func (unmarshalableStep) Type() step.StepType { return step.StepTypeRun }

func (unmarshalableStep) Title() string { return "boom" }

func (unmarshalableStep) ExitOnFailure() bool { return true }

func (unmarshalableStep) Resolve(
	_ string,
) step.Step {
	return unmarshalableStep{}
}

func (unmarshalableStep) MarshalJSON() ([]byte, error) {
	return nil, errBadStep
}

var errBadStep = errors.New("bad step")

func TestStorage_Save_SQLFailures(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		drop    string
		wantErr string
	}{
		{name: "version table missing", drop: "catalog_arrow_versions", wantErr: "clear versions"},
		{name: "os table missing", drop: "catalog_arrow_os", wantErr: "clear os"},
		{name: "arrow table missing", drop: "catalog_arrows", wantErr: "upsert arrow"},
		{name: "tag table missing", drop: "catalog_arrow_tags", wantErr: "clear tags"},
		{name: "fts table missing", drop: "catalog_arrows_fts", wantErr: "clear fts"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, s := newTestStoreWithDB(t)
			require.NoError(t, db.Exec("DROP TABLE "+tc.drop).Error)

			ns := domain.Namespace("github.com/user/chromium@v1.0.0")
			err := s.Save(context.Background(), richViewModel(ns))
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestStorage_Save_ChildWriteFailures(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		ddl     string
		drop    string
		wantErr string
	}{
		{
			name: "tag rejected",
			drop: "catalog_arrow_tags",
			ddl: `CREATE TABLE catalog_arrow_tags (
				namespace TEXT, tag TEXT CHECK (tag <> 'browser'),
				PRIMARY KEY (namespace, tag))`,
			wantErr: "write tag",
		},
		{
			name: "os rejected",
			drop: "catalog_arrow_os",
			ddl: `CREATE TABLE catalog_arrow_os (
				namespace TEXT, ref TEXT, os TEXT CHECK (os <> 'darwin/arm64'),
				PRIMARY KEY (namespace, ref, os))`,
			wantErr: "write os",
		},
		{
			name: "fts rejected",
			drop: "catalog_arrows_fts",
			ddl: `CREATE TABLE catalog_arrows_fts (
				namespace TEXT, name TEXT CHECK (name <> 'Chromium'),
				description TEXT, tags TEXT)`,
			wantErr: "write fts",
		},
		{
			name: "version rejected",
			drop: "catalog_arrow_versions",
			ddl: `CREATE TABLE catalog_arrow_versions (
				namespace TEXT, ref TEXT CHECK (ref <> 'v1.0.0'),
				installed_at INTEGER,
				user_installed NUMERIC, manifest BLOB,
				PRIMARY KEY (namespace, ref))`,
			wantErr: "upsert version",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			db, s := newTestStoreWithDB(t)
			require.NoError(t, db.Exec("DROP TABLE "+tc.drop).Error)
			require.NoError(t, db.Exec(tc.ddl).Error)

			ns := domain.Namespace("github.com/user/chromium@v1.0.0")
			err := s.Save(context.Background(), richViewModel(ns))
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestStorage_SaveVersion_UpsertsOneRow(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	bare := domain.Namespace("github.com/user/chromium")
	v1 := bare.WithRef("v1.0.0")
	v2 := bare.WithRef("v2.0.0")

	require.NoError(t, s.SaveVersion(context.Background(), v1, testArrow(v1)))
	require.NoError(t, s.SaveVersion(context.Background(), v2, testArrow(v2)))

	assert.Equal(t, int64(1), countRows(t, db, "catalog_arrows"))
	assert.Equal(t, int64(2), countRows(t, db, "catalog_arrow_versions"))

	found, err := s.FindByKey(context.Background(), bare.String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Len(t, found.Versions, 2)
}

func TestStorage_SaveVersion_ReplacesSameRef(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")

	require.NoError(t, s.SaveVersion(context.Background(), ns, testArrow(ns)))

	renamed := testArrow(ns)
	renamed.Name = "Chromium Beta"
	require.NoError(t, s.SaveVersion(context.Background(), ns, renamed))

	assert.Equal(t, int64(1), countRows(t, db, "catalog_arrow_versions"))

	found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, "Chromium Beta", found.Metadata.Name)
}

func TestStorage_SaveVersion_PreservesLastVersionCheckAt(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/chromium@v1.0.0")

	require.NoError(t, s.SaveVersion(context.Background(), ns, testArrow(ns)))
	require.NoError(t, db.Exec(
		`UPDATE catalog_arrow_versions SET last_version_check_at = ? WHERE namespace = ? AND ref = ?`,
		12345, ns.BareNamespace().String(), ns.Ref(),
	).Error)

	renamed := testArrow(ns)
	renamed.Name = "Chromium Beta"
	require.NoError(t, s.SaveVersion(context.Background(), ns, renamed))

	var got int64
	require.NoError(t, db.Raw(
		`SELECT last_version_check_at FROM catalog_arrow_versions WHERE namespace = ? AND ref = ?`,
		ns.BareNamespace().String(), ns.Ref(),
	).Scan(&got).Error)
	assert.Equal(t, int64(12345), got, "rewriting a manifest leaves the version check throttle alone")
}

func TestStorage_SaveVersion_SQLFailure(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	require.NoError(t, db.Exec(`DROP TABLE catalog_arrow_versions`).Error)

	ns := domain.Namespace("github.com/user/chromium@v1.0.0")
	err := s.SaveVersion(context.Background(), ns, testArrow(ns))
	require.ErrorContains(t, err, "upsert version")
}

func TestStorage_SaveVersion_MarshalError(
	t *testing.T,
) {
	s := newTestStore(t)
	ns := domain.Namespace("github.com/user/broken@v1.0.0")

	arrow := testArrow(ns)
	arrow.Targets = map[domain.OS]domain.Target{
		domain.OSLinuxAMD64: {
			Lifecycle: domain.TargetLifecycle{Install: step.StepList{unmarshalableStep{}}},
		},
	}

	err := s.SaveVersion(context.Background(), ns, arrow)
	require.ErrorContains(t, err, "storage: marshal manifest")
}

func TestStorage_SaveVersion_ClearOSError(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	require.NoError(t, db.Exec(`DROP TABLE catalog_arrow_os`).Error)

	ns := domain.Namespace("github.com/user/chromium@v1.0.0")
	err := s.SaveVersion(context.Background(), ns, testArrow(ns))
	require.ErrorContains(t, err, "clear os")
}

func installedAtOf(
	t *testing.T,
	db *gormdb.DB,
	bare string,
	ref string,
) int64 {
	t.Helper()
	var installed int64
	require.NoError(t, db.Raw(
		`SELECT installed_at FROM catalog_arrow_versions WHERE namespace = ? AND ref = ?`,
		bare, ref,
	).Scan(&installed).Error)
	return installed
}

func TestSaveVersion_WritesInstalledAt(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	arrow := testArrow(ns)
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	assert.Equal(
		t, arrow.InstalledAt.Unix(),
		installedAtOf(t, db, ns.BareNamespace().String(), "v1.0.0"),
	)
}

func TestInstalledAt_SurvivesVersionResave(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	bare := ns.BareNamespace().String()

	arrow := testArrow(ns)
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))
	require.Equal(t, arrow.InstalledAt.Unix(), installedAtOf(t, db, bare, "v1.0.0"))

	arrow.Name = "Chromium Nightly"
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	assert.Equal(t, arrow.InstalledAt.Unix(), installedAtOf(t, db, bare, "v1.0.0"), "a re-save must not reset the stamp")
}

func TestInstalledAt_SurvivesFullAggregateSave(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	arrow := testArrow(ns)
	require.NoError(t, s.Save(context.Background(), storage.ViewModel{
		Namespace: ns.BareNamespace(),
		Metadata:  arrow,
		Versions:  []storage.VersionRef{{Namespace: ns, Metadata: arrow}},
	}))

	assert.Equal(
		t, arrow.InstalledAt.Unix(),
		installedAtOf(t, db, ns.BareNamespace().String(), "v1.0.0"),
	)
}

func TestInstallStamp_ClearedStampRoundTripsAsZero(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	bare := ns.BareNamespace().String()

	arrow := testArrow(ns)
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	arrow.InstalledAt = time.Time{}
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	assert.Equal(t, time.Time{}.Unix(), installedAtOf(t, db, bare, "v1.0.0"))

	found, err := s.FindByKey(context.Background(), bare)
	require.NoError(t, err)
	require.NotNil(t, found)
	require.Len(t, found.Versions, 1)
	assert.True(t, found.Versions[0].Metadata.InstalledAt.IsZero())
}

func lastUsedAtOf(
	t *testing.T,
	db *gormdb.DB,
	bare string,
	ref string,
) int64 {
	t.Helper()
	var lastUsed int64
	require.NoError(t, db.Raw(
		`SELECT last_used_at FROM catalog_arrow_versions WHERE namespace = ? AND ref = ?`,
		bare, ref,
	).Scan(&lastUsed).Error)
	return lastUsed
}

func TestSaveVersion_WritesLastUsedAt(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	arrow := testArrow(ns)
	arrow.LastUsedAt = time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC)
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	assert.Equal(
		t, arrow.LastUsedAt.Unix(),
		lastUsedAtOf(t, db, ns.BareNamespace().String(), "v1.0.0"),
	)
}

func TestLastUsedAt_SurvivesVersionResave(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")
	bare := ns.BareNamespace().String()

	arrow := testArrow(ns)
	arrow.LastUsedAt = time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC)
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))
	require.Equal(t, arrow.LastUsedAt.Unix(), lastUsedAtOf(t, db, bare, "v1.0.0"))

	arrow.Name = "Chromium Nightly"
	require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

	assert.Equal(t, arrow.LastUsedAt.Unix(), lastUsedAtOf(t, db, bare, "v1.0.0"), "a re-save must not reset the stamp")
}

func TestLastUsedAt_SurvivesFullAggregateSave(
	t *testing.T,
) {
	db, s := newTestStoreWithDB(t)
	ns := domain.Namespace("github.com/user/pkg@v1.0.0")

	arrow := testArrow(ns)
	arrow.LastUsedAt = time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC)
	require.NoError(t, s.Save(context.Background(), storage.ViewModel{
		Namespace: ns.BareNamespace(),
		Metadata:  arrow,
		Versions:  []storage.VersionRef{{Namespace: ns, Metadata: arrow}},
	}))

	assert.Equal(
		t, arrow.LastUsedAt.Unix(),
		lastUsedAtOf(t, db, ns.BareNamespace().String(), "v1.0.0"),
	)
}

func TestStorage_KeepsWhetherAnAppWasPlaced(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		placed *bool
	}{
		{name: "not known"},
		{name: "placed", placed: new(true)},
		{name: "not placed", placed: new(false)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, s := newTestStoreWithDB(t)
			ns := domain.Namespace("github.com/user/chromium@v1.0.0")
			arrow := testArrow(ns)
			arrow.AppPlaced = tc.placed

			require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

			found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
			require.NoError(t, err)
			require.Len(t, found.Versions, 1)
			assert.Equal(t, tc.placed, found.Metadata.AppPlaced)
			assert.Equal(t, tc.placed, found.Versions[0].Metadata.AppPlaced)
		})
	}
}
