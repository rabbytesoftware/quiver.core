package index

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

func TestIndex_Upsert_InsertsRowAndIsSearchable(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)

	require.NoError(t, idx.Upsert(
		"github.com/user/repo@v1",
		"ARROW.md",
		testMeta(),
		now,
		testIndexTTL,
	))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "Chromium", rows[0].Meta.Arrow.Name)
	require.Equal(t, "v1", rows[0].Ref)
	require.Equal(t, "main", rows[0].Meta.Branch)
}

func TestIndex_Search_TrigramMatchesSubstring(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	for _, q := range []string{"chrom", "Chromium", "rowser", "browser"} {
		rows, err := idx.Search(Query{Text: q, Limit: 10}, now)
		require.NoError(t, err, q)
		require.Len(t, rows, 1, "query %q should match name, description or tag", q)
	}
}

func TestIndex_Search_NoMatchReturnsEmptyNotError(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "zzzzz", Limit: 10}, now)
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestIndex_Search_OSFilterExcludes(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	match, err := idx.Search(Query{Text: "chrom", OS: domain.OSLinuxAMD64, Limit: 10}, now)
	require.NoError(t, err)
	require.Len(t, match, 1)

	none, err := idx.Search(Query{Text: "chrom", OS: domain.OSWindowsAMD64, Limit: 10}, now)
	require.NoError(t, err)
	require.Empty(t, none)
}

func TestIndex_Search_ExcludesExpiredRowsBeforeSweep(
	t *testing.T,
) {
	idx := newTestIndex(t)
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), t0, 24*time.Hour))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, t0.Add(48*time.Hour))
	require.NoError(t, err)
	require.Empty(t, rows, "an expired row must not surface even if the sweep has not run")
}

func TestIndex_Search_RespectsLimit(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	for _, ns := range []string{"github.com/u/a@v1", "github.com/u/b@v1", "github.com/u/c@v1"} {
		require.NoError(t, idx.Upsert(
			domain.Namespace(ns),
			"ARROW.md", testMeta(), now, testIndexTTL,
		))
	}

	rows, err := idx.Search(Query{Text: "chrom", Limit: 2}, now)
	require.NoError(t, err)
	require.Len(t, rows, 2)
}

func TestIndex_Search_OSFilterAppliesToNamespaceOnlyMatch(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/acme/rocketship@v1", "ARROW.md", terseMeta(), now, testIndexTTL))

	hit, err := idx.Search(Query{Text: "rocketship", OS: domain.OSLinuxAMD64, Limit: 10}, now)
	require.NoError(t, err)
	assert.Len(t, hit, 1)

	miss, err := idx.Search(Query{Text: "rocketship", OS: domain.OSDarwinARM64, Limit: 10}, now)
	require.NoError(t, err)
	assert.Empty(t, miss)
}

func TestIndex_Search_EmptyTextReturnsEmpty(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "  ", Limit: 10}, now)
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestIndex_Search_HydratesFullMetadata(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
	require.NoError(t, err)
	require.Len(t, rows, 1)

	got := rows[0]
	require.Equal(t, domain.Namespace("github.com/u/r"), got.Namespace)
	require.Equal(t, "A fast web browser", got.Meta.Arrow.Description)
	require.Equal(t, "BSD-3-Clause", got.Meta.Arrow.License)
	require.Equal(t, "https://www.chromium.org", got.Meta.Arrow.URL)
	require.Equal(t, []string{"browser", "web"}, got.Meta.Arrow.Tags)
	require.Equal(t, "icon.png", got.Meta.Arrow.Media.Icon)
	require.Equal(t, "banner.png", got.Meta.Arrow.Media.Banner)
	require.Equal(t, []domain.OS{domain.OSLinuxAMD64}, got.Meta.OS)
	require.Equal(t, 42, got.Meta.Stars)
	require.Equal(t, "github.com", got.Meta.Source)
	require.True(t, got.SeenAt.Equal(now))
}

func TestIndex_Search_RoundTripsGenerator(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		generator *domain.ArrowGenerator
	}{
		{name: "declared arrow has no generator", generator: nil},
		{
			name:      "inferred arrow",
			generator: &domain.ArrowGenerator{Name: "fletcher/1", Confidence: "high"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			idx := newTestIndex(t)
			now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
			meta := testMeta()
			meta.Arrow.Generator = tc.generator
			require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", meta, now, testIndexTTL))

			rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			require.Equal(t, tc.generator, rows[0].Meta.Arrow.Generator)
		})
	}
}

func TestIndex_Search_ZeroLimitUsesDefault(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "chrom"}, now)
	require.NoError(t, err)
	require.Len(t, rows, 1)
}

func TestIndex_Search_QueryError(
	t *testing.T,
) {
	idx := newTestIndex(t)
	require.NoError(t, idx.db.Exec(`DROP TABLE vault_arrows_fts`).Error)

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, time.Now())
	require.Error(t, err)
	assert.Nil(t, rows)
}

func TestIndex_Hydrate_ChildLoadFailures(
	t *testing.T,
) {
	for _, dropped := range []string{"vault_arrow_tags", "vault_arrow_os"} {
		t.Run(dropped, func(t *testing.T) {
			idx := newTestIndex(t)
			now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
			require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))
			require.NoError(t, idx.db.Exec("DROP TABLE "+dropped).Error)

			rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)
			require.Error(t, err)
			assert.Nil(t, rows)
		})
	}
}

func TestIndex_Search_KeepsTheConfidenceOnThisMachine(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	meta := testMeta()
	meta.Arrow.Generator = &domain.ArrowGenerator{
		Name:       "fletcher/1",
		Confidence: "medium",
		Platforms: map[domain.OS]assessment.Assessment{
			domain.CurrentOS(): {Confidence: "high"},
			"another/machine":  {Confidence: "medium", Warnings: []string{"emulated"}},
		},
	}
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", meta, now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 10}, now)

	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, &domain.ArrowGenerator{
		Name:       "fletcher/1",
		Confidence: "medium",
		Platforms:  map[domain.OS]assessment.Assessment{domain.CurrentOS(): {Confidence: "high"}},
	}, rows[0].Meta.Arrow.Generator)
}
