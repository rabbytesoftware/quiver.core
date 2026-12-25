package index

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const testIndexTTL = 720 * time.Hour

func newTestIndex(
	t *testing.T,
) *Index {
	t.Helper()
	idx, err := Open(filepath.Join(t.TempDir(), "index.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = idx.Close() })
	return idx
}

func testMeta() Meta {
	return Meta{
		Arrow: domain.ArrowMeta{
			Name:        "Chromium",
			Description: "A fast web browser",
			License:     "BSD-3-Clause",
			URL:         "https://www.chromium.org",
			Tags:        []string{"browser", "web"},
			Media:       domain.ArrowMedia{Icon: "icon.png", Banner: "banner.png"},
		},
		OS:     []domain.OS{domain.OSLinuxAMD64},
		Stars:  42,
		Source: "github.com",
		Branch: "main",
	}
}

func TestOpenIndex_CreatesSchema(
	t *testing.T,
) {
	idx, err := Open(filepath.Join(t.TempDir(), "index.db"))
	require.NoError(t, err)
	require.NotNil(t, idx)
	t.Cleanup(func() { _ = idx.Close() })

	var n int64
	require.NoError(t, idx.db.Raw(
		`SELECT count(*) FROM sqlite_master WHERE name = 'vault_arrows_fts'`,
	).Scan(&n).Error)
	require.Equal(t, int64(1), n, "FTS5 virtual table must exist")
}

func TestOpenIndex_IsIdempotent(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "index.db")

	first, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, second.Close())
}

func TestOpenIndex_ColumnsAreStable(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		table   string
		columns []string
	}{
		{
			name:  "vault_arrows",
			table: "vault_arrows",
			columns: []string{
				"namespace", "ref", "name", "description", "license", "url",
				"icon", "banner", "stars", "source", "filename", "branch",
				"seen_at", "row_expire_at", "generator", "confidence",
				"host_confidence", "extends", "extension_type", "accepts",
			},
		},
		{
			name:    "vault_arrow_tags",
			table:   "vault_arrow_tags",
			columns: []string{"namespace", "ref", "tag"},
		},
		{
			name:    "vault_arrow_os",
			table:   "vault_arrow_os",
			columns: []string{"namespace", "ref", "os"},
		},
	}

	idx := newTestIndex(t)

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var columns []string
			require.NoError(t, idx.db.Raw(
				`SELECT name FROM pragma_table_info(?) ORDER BY cid`, tc.table,
			).Scan(&columns).Error)
			require.Equal(t, tc.columns, columns)
		})
	}
}

func TestOpenIndex_OpenError(
	t *testing.T,
) {
	idx, err := Open(filepath.Join(t.TempDir(), "missing", "index.db"))
	require.Error(t, err)
	assert.Nil(t, idx)
}

func readOnlyDSN(
	path string,
) string {
	return "file:" + path + "?mode=ro"
}

func indexTables() []string {
	return []string{"vault_arrows", "vault_arrow_tags", "vault_arrow_os", "vault_arrows_fts"}
}

func tableRows(
	t *testing.T,
	idx *Index,
	table string,
) int64 {
	t.Helper()
	var n int64
	require.NoError(t, idx.db.Raw("SELECT COUNT(*) FROM "+table).Scan(&n).Error)
	return n
}

func seedIndex(
	t *testing.T,
	idx *Index,
) {
	t.Helper()
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))
}

func assertSeedIntact(
	t *testing.T,
	idx *Index,
	dropped string,
) {
	t.Helper()
	want := map[string]int64{"vault_arrows": 1, "vault_arrow_tags": 2, "vault_arrow_os": 1, "vault_arrows_fts": 1}
	for _, table := range indexTables() {
		if table != dropped {
			assert.Equal(t, want[table], tableRows(t, idx, table), table)
		}
	}
}

func TestOpenIndex_MigrateError(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "index.db")
	db, err := adapterSQLite.OpenDB(path)
	require.NoError(t, err)
	require.NoError(t, db.Exec(`CREATE TABLE seed (x INTEGER)`).Error)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	idx, err := Open(readOnlyDSN(path))
	require.Error(t, err)
	assert.Nil(t, idx)
}

func TestOpenIndex_CreateFTSError(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "index.db")
	idx, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, idx.db.Exec(`DROP TABLE vault_arrows_fts`).Error)
	require.NoError(t, idx.Close())

	reopened, err := Open(readOnlyDSN(path))
	require.Error(t, err)
	assert.Nil(t, reopened)
}

func TestIndex_Close_InvalidDB(
	t *testing.T,
) {
	i := &Index{db: &gorm.DB{Config: &gorm.Config{}}}
	require.Error(t, i.Close())
}

type starFind struct {
	ns    domain.Namespace
	stars int
	at    time.Time
}

func TestIndex_Close_ReleasesTheDatabaseHandle(
	t *testing.T,
) {
	idx, err := Open(filepath.Join(t.TempDir(), "index.db"))
	require.NoError(t, err)

	require.NoError(t, idx.Close())

	sqlDB, err := idx.db.DB()
	require.NoError(t, err)
	assert.Zero(t, sqlDB.Stats().OpenConnections)
}
