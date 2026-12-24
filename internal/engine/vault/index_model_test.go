package vault

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
)

func TestIndexMetaOf(
	t *testing.T,
) {
	meta := domain.ArrowMeta{Name: "Jira", Tags: []string{"quiver-ext-crowbar"}}
	targets := map[domain.OS]domain.Target{domain.OSWindowsAMD64: {}, domain.OSLinuxAMD64: {}}
	platforms := []domain.OS{domain.OSLinuxAMD64, domain.OSWindowsAMD64}
	types := []domain.ExtensionType{{Key: "theme"}}
	testCases := []struct {
		name string
		in   domain.Arrow
		want IndexMeta
	}{
		{name: "a whole arrow", in: domain.Arrow{ArrowMeta: meta, Targets: targets}, want: IndexMeta{Arrow: meta, OS: platforms}},
		{
			name: "an extension",
			in: domain.Arrow{
				ArrowMeta: meta, Targets: targets, Extensions: types,
				Extends: &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"},
			},
			want: IndexMeta{Arrow: meta, OS: platforms, Extends: "github.com/char2cs/crowbar", ExtensionType: "theme"},
		},
		{
			name: "a parent",
			in:   domain.Arrow{ArrowMeta: meta, Targets: targets, Extensions: types},
			want: IndexMeta{Arrow: meta, OS: platforms, Accepts: types},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IndexMetaOf(tc.in))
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
		change func(meta *IndexMeta)
	}{
		{name: "a whole arrow", change: func(*IndexMeta) {}},
		{name: "an extension", change: func(meta *IndexMeta) {
			meta.Extends, meta.ExtensionType = "github.com/char2cs/crowbar", "theme"
		}},
		{name: "a parent", change: func(meta *IndexMeta) { meta.Accepts = accepts }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			idx, now, meta := newTestIndex(t), time.Unix(1_800_000_000, 0).UTC(), testMeta()
			tc.change(&meta)
			require.NoError(t, idx.upsert("github.com/u/r@v1", ManifestFile{Filename: "ARROW.md"}, meta, now, testIndexTTL))

			rows, err := idx.search(IndexQuery{Text: "chrom"}, now)

			require.NoError(t, err)
			assert.Equal(t, []IndexRow{{Namespace: "github.com/u/r", Ref: "v1", Meta: meta, SeenAt: now}}, rows)
		})
	}
}

func TestIndex_Search_AcceptedTypesThatAreDamaged(
	t *testing.T,
) {
	idx, now := newTestIndex(t), time.Unix(1_800_000_000, 0)
	require.NoError(t, idx.upsert("github.com/u/r@v1", ManifestFile{Filename: "ARROW.md"}, testMeta(), now, testIndexTTL))
	require.NoError(t, idx.db.Exec(`UPDATE vault_arrows SET accepts = '{'`).Error)

	_, err := idx.search(IndexQuery{Text: "chrom"}, now)

	require.ErrorContains(t, err, "vault index: read the accepted types")
}
