package index

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestIndex_EvictExpired_RemovesRowAndFTS(
	t *testing.T,
) {
	idx := newTestIndex(t)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), t0, 24*time.Hour))

	require.NoError(t, idx.EvictExpired(t0.Add(48*time.Hour)))

	var n int64
	require.NoError(t, idx.db.Raw(`SELECT count(*) FROM vault_arrows_fts`).Scan(&n).Error)
	require.Equal(t, int64(0), n, "FTS entry must be removed with the row")

	var tags int64
	require.NoError(t, idx.db.Raw(`SELECT count(*) FROM vault_arrow_tags`).Scan(&tags).Error)
	require.Equal(t, int64(0), tags, "child rows must be removed with the row")

	var oses int64
	require.NoError(t, idx.db.Raw(`SELECT count(*) FROM vault_arrow_os`).Scan(&oses).Error)
	require.Equal(t, int64(0), oses, "os rows must be removed with the row")
}

func TestIndex_EvictExpired_KeepsLiveRows(
	t *testing.T,
) {
	idx := newTestIndex(t)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), t0, testIndexTTL))

	require.NoError(t, idx.EvictExpired(t0.Add(48*time.Hour)))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, t0.Add(48*time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

func TestIndex_UpsertAfterEviction_CreatesFreshRow(
	t *testing.T,
) {
	idx := newTestIndex(t)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ns := domain.Namespace("github.com/u/r@v1")
	require.NoError(t, idx.Upsert(ns, "ARROW.md", testMeta(), t0, 24*time.Hour))

	t1 := t0.Add(48 * time.Hour)
	require.NoError(t, idx.EvictExpired(t1))
	require.NoError(t, idx.Upsert(ns, "ARROW.md", testMeta(), t1, testIndexTTL))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, t1)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.True(t, rows[0].SeenAt.Equal(t1), "resurrected row must carry fresh fields, not stale ones")
}

func TestIndex_Forget_RemovesAllRefs(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))
	require.NoError(t, idx.Upsert("github.com/u/r@v2", "ARROW.md", testMeta(), now, testIndexTTL))

	require.NoError(t, idx.Forget("github.com/u/r"))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
	require.NoError(t, err)
	require.Empty(t, rows)

	var tags int64
	require.NoError(t, idx.db.Raw(`SELECT count(*) FROM vault_arrow_tags`).Scan(&tags).Error)
	require.Equal(t, int64(0), tags)

	var oses int64
	require.NoError(t, idx.db.Raw(`SELECT count(*) FROM vault_arrow_os`).Scan(&oses).Error)
	require.Equal(t, int64(0), oses)
}

func TestIndex_Forget_UnknownNamespaceIsNoOp(
	t *testing.T,
) {
	idx := newTestIndex(t)
	require.NoError(t, idx.Forget("github.com/nope/nope"))
}

func TestIndex_Forget_RefIsStrippedFromNamespace(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	require.NoError(t, idx.Forget("github.com/u/r@v1"))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestIndex_EvictExpired_SelectError(
	t *testing.T,
) {
	idx := newTestIndex(t)
	require.NoError(t, idx.db.Exec(`DROP TABLE vault_arrows`).Error)

	require.Error(t, idx.EvictExpired(time.Now()))
}

func TestIndex_EvictExpired_DeleteErrorRollsBack(
	t *testing.T,
) {
	idx := newTestIndex(t)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), t0, 24*time.Hour))
	require.NoError(t, idx.db.Exec(`DROP TABLE vault_arrow_tags`).Error)

	require.Error(t, idx.EvictExpired(t0.Add(48*time.Hour)))
	assert.Equal(t, int64(1), tableRows(t, idx, "vault_arrows"))
}

func TestIndex_Forget_SQLFailuresRollBack(
	t *testing.T,
) {
	for _, dropped := range indexTables() {
		t.Run(dropped, func(t *testing.T) {
			idx := newTestIndex(t)
			seedIndex(t, idx)
			require.NoError(t, idx.db.Exec("DROP TABLE "+dropped).Error)

			require.Error(t, idx.Forget("github.com/u/r"))
			assertSeedIntact(t, idx, dropped)
		})
	}
}

func deleteSeeded(
	tx *gorm.DB,
) error {
	return deleteKey(tx, "github.com/u/r", "v1")
}

func TestDeleteKey_SQLFailuresRollBack(
	t *testing.T,
) {
	for _, dropped := range indexTables() {
		t.Run(dropped, func(t *testing.T) {
			idx := newTestIndex(t)
			seedIndex(t, idx)
			require.NoError(t, idx.db.Exec("DROP TABLE "+dropped).Error)

			err := idx.db.Transaction(deleteSeeded)
			require.Error(t, err)
			assertSeedIntact(t, idx, dropped)
		})
	}
}
