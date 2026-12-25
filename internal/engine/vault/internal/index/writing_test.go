package index

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestIndex_Upsert_IsIdempotent(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	ns := domain.Namespace("github.com/user/repo@v1")

	for range 3 {
		require.NoError(t, idx.Upsert(ns, "ARROW.md", testMeta(), now, testIndexTTL))
	}

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
	require.NoError(t, err)
	require.Len(t, rows, 1, "repeated upserts must not duplicate rows or FTS entries")
}

func TestIndex_Upsert_TwoRefsAreSeparateRows(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)

	require.NoError(t, idx.Upsert("github.com/user/repo@v1", "ARROW.md", testMeta(), now, testIndexTTL))
	require.NoError(t, idx.Upsert("github.com/user/repo@v2", "ARROW.md", testMeta(), now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
	require.NoError(t, err)
	require.Len(t, rows, 2)
}

func TestIndex_Upsert_SlidingExpiryResetsClock(
	t *testing.T,
) {
	idx := newTestIndex(t)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ns := domain.Namespace("github.com/user/repo@v1")

	require.NoError(t, idx.Upsert(ns, "ARROW.md", testMeta(), t0, testIndexTTL))
	t1 := t0.Add(29 * 24 * time.Hour)
	require.NoError(t, idx.Upsert(ns, "ARROW.md", testMeta(), t1, testIndexTTL))
	t2 := t1.Add(29 * 24 * time.Hour)
	require.NoError(t, idx.EvictExpired(t2))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, t2)
	require.NoError(t, err)
	require.Len(t, rows, 1, "re-save must slide row_expire_at forward")
	require.True(t, rows[0].SeenAt.Equal(t1), "seen_at must move on re-save")
}

func TestIndex_Upsert_SQLFailuresRollBack(
	t *testing.T,
) {
	for _, dropped := range indexTables() {
		t.Run(dropped, func(t *testing.T) {
			idx := newTestIndex(t)
			require.NoError(t, idx.db.Exec("DROP TABLE "+dropped).Error)

			err := idx.Upsert(
				"github.com/u/r@v1",
				"ARROW.md",
				testMeta(),
				time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC),
				testIndexTTL,
			)
			require.Error(t, err)
			assertEmptyBesides(t, idx, dropped)
		})
	}
}

func assertEmptyBesides(
	t *testing.T,
	idx *Index,
	dropped string,
) {
	t.Helper()
	for _, table := range indexTables() {
		if table == dropped {
			continue
		}
		assert.Zero(t, tableRows(t, idx, table), table)
	}
}

func TestReplaceChildRows_WriteTagError(
	t *testing.T,
) {
	idx := newTestIndex(t)
	require.NoError(t, idx.db.Exec(`DROP TABLE vault_arrow_tags`).Error)
	require.NoError(t, idx.db.Exec(`CREATE TABLE vault_arrow_tags (
		namespace TEXT, ref TEXT, tag TEXT CHECK (tag <> 'browser'),
		PRIMARY KEY (namespace, ref, tag))`).Error)

	err := replaceChildRows(idx.db, "github.com/u/r", "v1", testMeta())
	require.Error(t, err)
	assert.Zero(t, tableRows(t, idx, "vault_arrow_tags"))
	assert.Zero(t, tableRows(t, idx, "vault_arrow_os"), "writing stops at the first failed tag")
}

func TestReplaceChildRows_WriteOSError(
	t *testing.T,
) {
	idx := newTestIndex(t)
	require.NoError(t, idx.db.Exec(`DROP TABLE vault_arrow_os`).Error)
	require.NoError(t, idx.db.Exec(`CREATE TABLE vault_arrow_os (
		namespace TEXT, ref TEXT, os TEXT CHECK (os <> 'linux/amd64'),
		PRIMARY KEY (namespace, ref, os))`).Error)

	err := replaceChildRows(idx.db, "github.com/u/r", "v1", testMeta())
	require.Error(t, err)
	assert.Equal(t, int64(2), tableRows(t, idx, "vault_arrow_tags"), "tags are written before the os rows")
	assert.Zero(t, tableRows(t, idx, "vault_arrow_os"))
}

func TestReplaceFTS_WriteError(
	t *testing.T,
) {
	idx := newTestIndex(t)
	require.NoError(t, idx.db.Exec(`DROP TABLE vault_arrows_fts`).Error)
	require.NoError(t, idx.db.Exec(`CREATE TABLE vault_arrows_fts (
		namespace TEXT, ref TEXT, name TEXT CHECK (name <> 'Chromium'),
		description TEXT, tags TEXT)`).Error)

	err := replaceFTS(idx.db, "github.com/u/r", "v1", testMeta())
	require.Error(t, err)
	assert.Zero(t, tableRows(t, idx, "vault_arrows_fts"))
}

func TestIndex_Upsert_ConcurrentSameKeyConverges(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	ns := domain.Namespace("github.com/u/r@v1")

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() { errs <- idx.Upsert(ns, "ARROW.md", testMeta(), now, testIndexTTL) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

func TestIndex_Upsert_DuplicateTagInManifest(
	t *testing.T,
) {
	idx := newTestIndex(t)

	meta := testMeta()
	meta.Arrow.Tags = []string{"browser", "browser", "web"}

	require.NoError(t, idx.Upsert(
		domain.Namespace("github.com/acme/chromium@v1"),
		"arrow.yaml",
		meta, time.Now(), testIndexTTL,
	))

	rows, err := idx.Search(Query{Text: "Chromium"}, time.Now())
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, []string{"browser", "web"}, rows[0].Meta.Arrow.Tags,
		"a repeated tag must be stored once, not fail the write")
}

func indexWith(
	t *testing.T,
	finds []starFind,
) *Index {
	t.Helper()
	idx := newTestIndex(t)
	for _, find := range finds {
		meta := testMeta()
		meta.Stars = find.stars
		require.NoError(t, idx.Upsert(find.ns, "ARROW.md", meta, find.at, testIndexTTL))
	}
	return idx
}

func TestIndex_FindStars(
	t *testing.T,
) {
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	testCases := []struct {
		name  string
		found []starFind
		ask   domain.Namespace
		want  *int
	}{
		{name: "never seen", ask: "github.com/u/r"},
		{
			name:  "never learned",
			found: []starFind{{ns: "github.com/u/r@v1", at: now}},
			ask:   "github.com/u/r",
		},
		{
			name:  "any version answers for the repository",
			found: []starFind{{ns: "github.com/u/r@v1", stars: 42, at: now}},
			ask:   "github.com/u/r@v2",
			want:  new(42),
		},
		{
			name:  "an arrow of a collection reads its repository",
			found: []starFind{{ns: "github.com/u/r@v1", stars: 42, at: now}},
			ask:   "github.com/u/r/tool@v1",
			want:  new(42),
		},
		{
			name: "the newest find wins",
			found: []starFind{
				{ns: "github.com/u/r@v2", stars: 50, at: now},
				{ns: "github.com/u/r@v1", stars: 42, at: now.Add(-time.Hour)},
			},
			ask:  "github.com/u/r",
			want: new(50),
		},
		{
			name:  "a fork is a repository of its own",
			found: []starFind{{ns: "github.com/u/r@v1", stars: 42, at: now}},
			ask:   "github.com/fork/r",
		},
		{
			name:  "expired",
			found: []starFind{{ns: "github.com/u/r@v1", stars: 42, at: now.Add(-testIndexTTL)}},
			ask:   "github.com/u/r",
		},
		{
			name: "a later write without a number keeps the one learned",
			found: []starFind{
				{ns: "github.com/u/r@v1", stars: 42, at: now.Add(-time.Hour)},
				{ns: "github.com/u/r@v1", at: now},
			},
			ask:  "github.com/u/r",
			want: new(42),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			idx := indexWith(t, tc.found)

			got, err := idx.FindStars(tc.ask, now)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestIndex_FindStars_QueryError(
	t *testing.T,
) {
	idx := newTestIndex(t)
	require.NoError(t, idx.db.Exec(`DROP TABLE vault_arrows`).Error)

	got, err := idx.FindStars("github.com/u/r", time.Unix(0, 0))

	require.Error(t, err)
	assert.Nil(t, got)
}
