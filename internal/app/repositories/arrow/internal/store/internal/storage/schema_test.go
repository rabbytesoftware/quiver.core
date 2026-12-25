package storage_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gormdb "gorm.io/gorm"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/storage"
)

func TestNewSchema_CreatesFTSTable(
	t *testing.T,
) {
	db := newTestDB(t)

	require.NoError(t, storage.NewSchema(db))

	var n int64
	require.NoError(t, db.Raw(
		`SELECT count(*) FROM sqlite_master WHERE name = 'catalog_arrows_fts'`,
	).Scan(&n).Error)
	require.Equal(t, int64(1), n)
}

func TestNewSchema_CreatesEveryTable(
	t *testing.T,
) {
	db := newTestDB(t)

	require.NoError(t, storage.NewSchema(db))

	for _, table := range []string{
		"catalog_arrows",
		"catalog_arrow_versions",
		"catalog_arrow_tags",
		"catalog_arrow_os",
	} {
		var n int64
		require.NoError(t, db.Raw(
			`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table,
		).Scan(&n).Error)
		assert.Equal(t, int64(1), n, "table %s must exist", table)
	}
}

func TestNewSchema_IsIdempotent(
	t *testing.T,
) {
	db := newTestDB(t)

	require.NoError(t, storage.NewSchema(db))
	require.NoError(t, storage.NewSchema(db))
}

func TestNewSchema_ColumnsAreStable(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		table   string
		columns []string
	}{
		{
			name:  "catalog_arrows",
			table: "catalog_arrows",
			columns: []string{
				"namespace", "name", "description", "license", "url",
				"icon", "banner", "provenance", "user_installed", "updated_at",
			},
		},
		{
			name:  "catalog_arrow_versions",
			table: "catalog_arrow_versions",
			columns: []string{
				"namespace", "ref", "installed_at", "last_used_at",
				"last_version_check_at", "user_installed", "manifest",
				"extends", "extension_type",
			},
		},
		{
			name:    "catalog_arrow_tags",
			table:   "catalog_arrow_tags",
			columns: []string{"namespace", "tag"},
		},
		{
			name:    "catalog_arrow_os",
			table:   "catalog_arrow_os",
			columns: []string{"namespace", "ref", "os"},
		},
	}

	db := newTestDB(t)
	require.NoError(t, storage.NewSchema(db))

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.columns, tableColumns(t, db, tc.table), "a renamed column would leave the old one behind with its data")
		})
	}
}

func tableColumns(
	t *testing.T,
	db *gormdb.DB,
	table string,
) []string {
	t.Helper()
	var columns []string
	require.NoError(t, db.Raw(
		`SELECT name FROM pragma_table_info(?) ORDER BY cid`, table,
	).Scan(&columns).Error)
	return columns
}

func readOnlyDSN(
	path string,
) string {
	return "file:" + path + "?mode=ro"
}

func TestNewSchema_MigrateError(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "store.db")
	db := openTestDB(t, path)
	require.NoError(t, db.Exec(`CREATE TABLE seed (x INTEGER)`).Error)
	require.NoError(t, adapterSQLite.CloseDB(db))

	ro := openTestDB(t, readOnlyDSN(path))

	require.ErrorContains(t, storage.NewSchema(ro), "storage: migrate")
}

func TestNewSchema_LibraryOfAnOlderCore_KeepsItsRows(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "store.db")
	db := openTestDB(t, path)
	s, err := storage.New(db)
	require.NoError(t, err)
	whole := testArrow("github.com/user/chromium@v1.0.0")
	require.NoError(t, s.SaveVersion(t.Context(), whole.Namespace, whole))
	for _, statement := range []string{
		`DROP INDEX idx_catalog_arrow_versions_extends`,
		`ALTER TABLE catalog_arrow_versions DROP COLUMN extends`,
		`ALTER TABLE catalog_arrow_versions DROP COLUMN extension_type`,
	} {
		require.NoError(t, db.Exec(statement).Error)
	}

	s, err = storage.New(db)
	require.NoError(t, err)
	found, err := s.Search(t.Context(), storage.Query{Text: "chromium"})

	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, whole.Name, found[0].Metadata.Name)
}

func TestNewSchema_CreateFTSError(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "store.db")
	db := openTestDB(t, path)
	require.NoError(t, storage.NewSchema(db))
	require.NoError(t, db.Exec(`DROP TABLE catalog_arrows_fts`).Error)
	require.NoError(t, adapterSQLite.CloseDB(db))

	ro := openTestDB(t, readOnlyDSN(path))

	require.ErrorContains(t, storage.NewSchema(ro), "storage: create fts")
}

func TestVersionSchema_HasNoColumnRestatingTheRef(
	t *testing.T,
) {
	db, _ := newTestStoreWithDB(t)

	var columns []string
	require.NoError(t, db.Raw(
		`SELECT name FROM pragma_table_info('catalog_arrow_versions')`,
	).Scan(&columns).Error)

	assert.NotContains(t, columns, "resolved_branch")
	assert.NotContains(t, columns, "installed_ref", "the ref column already names it")
	assert.Contains(t, columns, "ref")
	assert.Contains(t, columns, "installed_at")
	assert.Contains(t, columns, "last_used_at")
}
