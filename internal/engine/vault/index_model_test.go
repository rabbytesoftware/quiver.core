package vault

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

func TestArrowIndexRow_KeepsTheGenerator(
	t *testing.T,
) {
	here := map[domain.OS]assessment.Assessment{domain.CurrentOS(): {Confidence: "high"}}
	testCases := []struct {
		name  string
		given *domain.ArrowGenerator
	}{
		{name: "a declared arrow has none"},
		{name: "without this machine", given: &domain.ArrowGenerator{Name: "fletcher", Confidence: "medium"}},
		{name: "with this machine", given: &domain.ArrowGenerator{Name: "fletcher", Confidence: "medium", Platforms: here}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			row := arrowIndexRow{}

			row.setGenerator(tc.given)

			assert.Equal(t, tc.given, row.generator())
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
	require.NoError(t, idx.upsert("github.com/u/r@v1", ManifestFile{Filename: "ARROW.md"}, meta, now, testIndexTTL))

	rows, err := idx.search(IndexQuery{Text: "chrom", Limit: 10}, now)

	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, &domain.ArrowGenerator{
		Name:       "fletcher/1",
		Confidence: "medium",
		Platforms:  map[domain.OS]assessment.Assessment{domain.CurrentOS(): {Confidence: "high"}},
	}, rows[0].Meta.Arrow.Generator)
}

type starFind struct {
	ns    domain.Namespace
	stars int
	at    time.Time
}

func indexWith(
	t *testing.T,
	finds []starFind,
) *index {
	t.Helper()
	idx := newTestIndex(t)
	for _, find := range finds {
		meta := testMeta()
		meta.Stars = find.stars
		require.NoError(t, idx.upsert(find.ns, ManifestFile{Filename: "ARROW.md"}, meta, find.at, testIndexTTL))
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

			got, err := idx.findStars(tc.ask, now)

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

	got, err := idx.findStars("github.com/u/r", time.Unix(0, 0))

	require.Error(t, err)
	assert.Nil(t, got)
}
