package index

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

func TestArrowIndexRow_TableName(
	t *testing.T,
) {
	assert.Equal(t, "vault_arrows", arrowIndexRow{}.TableName())
}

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

func TestIndex_Search_GivesBackWhatAnArrowExtendsAndAccepts(
	t *testing.T,
) {
	accepts := []domain.ExtensionType{
		{Key: "theme", Label: "Theme", Plural: "Themes", Rules: map[string]domain.StepRule{"install": {Run: []string{"paint *"}}}},
		{Key: "extension", Label: "Extension", Plural: "Extensions", Allow: []allowance.Allowance{allowance.Ports}},
	}
	testCases := []struct {
		name   string
		change func(meta *Meta)
	}{
		{name: "a whole arrow", change: func(*Meta) {}},
		{name: "an extension", change: func(meta *Meta) {
			meta.Extends, meta.ExtensionType = "github.com/char2cs/crowbar", "theme"
		}},
		{name: "a parent", change: func(meta *Meta) { meta.Accepts = accepts }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			idx, now, meta := newTestIndex(t), time.Unix(1_800_000_000, 0).UTC(), testMeta()
			tc.change(&meta)
			require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", meta, now, testIndexTTL))

			rows, err := idx.Search(Query{Text: "chrom"}, now)

			require.NoError(t, err)
			assert.Equal(t, []Row{{Namespace: "github.com/u/r", Ref: "v1", Meta: meta, SeenAt: now}}, rows)
		})
	}
}

func TestIndex_Search_AcceptedTypesThatAreDamaged(
	t *testing.T,
) {
	idx, now := newTestIndex(t), time.Unix(1_800_000_000, 0)
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))
	require.NoError(t, idx.db.Exec(`UPDATE vault_arrows SET accepts = '{'`).Error)

	_, err := idx.Search(Query{Text: "chrom"}, now)

	require.ErrorContains(t, err, "vault index: read the accepted types")
}
