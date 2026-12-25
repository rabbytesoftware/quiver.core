package index

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestIndex_Search_LimitCountsNamespacesNotRefs(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	popular := testMeta()
	popular.Stars = 100
	for _, ref := range []string{"v1", "v2", "v3"} {
		require.NoError(t, idx.Upsert(
			domain.Namespace("github.com/u/multi@"+ref),
			"ARROW.md", popular, now, testIndexTTL,
		))
	}
	require.NoError(t, idx.Upsert("github.com/u/single@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "chrom", Limit: 2}, now)
	require.NoError(t, err)

	namespaces := map[domain.Namespace]int{}
	for _, row := range rows {
		namespaces[row.Namespace]++
	}
	assert.Equal(t, map[domain.Namespace]int{
		"github.com/u/multi":  3,
		"github.com/u/single": 1,
	}, namespaces)
}

func terseMeta() Meta {
	return Meta{
		Arrow: domain.ArrowMeta{Name: "app", Description: "tool", Tags: []string{"cli"}},
		OS:    []domain.OS{domain.OSLinuxAMD64},
	}
}

func TestIndex_Search_TokenMatching(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	require.NoError(t, idx.Upsert("github.com/acme/rocketship@v1", "ARROW.md", terseMeta(), now, testIndexTTL))
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	testCases := []struct {
		name string
		text string
		want []domain.Namespace
	}{
		{"repository name", "rocketship", []domain.Namespace{"github.com/acme/rocketship"}},
		{"owner and repo", "acme/rocket", []domain.Namespace{"github.com/acme/rocketship"}},
		{"query shorter than a trigram", "ap", []domain.Namespace{"github.com/acme/rocketship"}},
		{"two chars in namespace", "cm", []domain.Namespace{"github.com/acme/rocketship"}},
		{"words in different fields", "rocket cli", []domain.Namespace{"github.com/acme/rocketship"}},
		{"every token must match", "rocket browser", []domain.Namespace{}},
		{"multi word in one field", "fast web", []domain.Namespace{"github.com/u/r"}},
		{"case insensitive", "ROCKETSHIP", []domain.Namespace{"github.com/acme/rocketship"}},
		{"like wildcard is literal", "roc%", []domain.Namespace{}},
		{"underscore is literal", "r_cket", []domain.Namespace{}},
		{"backslash is literal", `a\c`, []domain.Namespace{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := idx.Search(Query{Text: tc.text, Limit: 10}, now)
			require.NoError(t, err)

			assert.ElementsMatch(t, tc.want, namesOf(rows))
		})
	}
}

func namesOf(
	rows []Row,
) []domain.Namespace {
	names := make([]domain.Namespace, len(rows))
	for i, row := range rows {
		names[i] = row.Namespace
	}
	return names
}

func TestIndex_Search_RanksTrigramMatchesFirst(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	byNamespace := terseMeta()
	byNamespace.Stars = 1000
	byNamespace.Arrow.Name = "other"
	require.NoError(t, idx.Upsert("github.com/u/chromium-fork@v1", "ARROW.md", byNamespace, now, testIndexTTL))
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", testMeta(), now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "chromium", Limit: 10}, now)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, domain.Namespace("github.com/u/r"), rows[0].Namespace)
}

func TestIndex_Search_QuerySyntaxCharactersAreLiteral(
	t *testing.T,
) {
	idx := newTestIndex(t)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	meta := testMeta()
	meta.Arrow.Name = "quiver-core"
	require.NoError(t, idx.Upsert("github.com/u/r@v1", "ARROW.md", meta, now, testIndexTTL))

	rows, err := idx.Search(Query{Text: "quiver-core", Limit: 10}, now)
	require.NoError(t, err)
	require.Len(t, rows, 1, "a hyphen is FTS5 query syntax and must be matched literally")

	for _, q := range []string{`"`, `*`, `chrom OR`, `NEAR(`, `^`} {
		_, err := idx.Search(Query{Text: q, Limit: 10}, now)
		require.NoError(t, err, "query %q must not be parsed as FTS5 syntax", q)
	}
}

func TestIndex_Search_ExtensionsOfOneArrow(
	t *testing.T,
) {
	const crowbar = domain.Namespace("github.com/char2cs/crowbar")
	idx, now := newTestIndex(t), time.Unix(1_800_000_000, 0)
	for ns, extends := range map[domain.Namespace]domain.Extends{
		"github.com/user/whole@v1":  {},
		"github.com/user/theme@v1":  {Arrow: crowbar, Type: "theme"},
		"github.com/user/plugin@v1": {Arrow: crowbar, Type: "extension"},
		"github.com/user/forked@v1": {Arrow: "github.com/fork/crowbar", Type: "theme"},
	} {
		meta := testMeta()
		meta.Extends, meta.ExtensionType = extends.Arrow, extends.Type
		require.NoError(t, idx.Upsert(ns, "ARROW.md", meta, now, testIndexTTL))
	}
	testCases := []struct {
		name  string
		query Query
		want  []domain.Namespace
	}{
		{
			name:  "every arrow",
			query: Query{Text: "chromium"},
			want:  []domain.Namespace{"github.com/user/forked", "github.com/user/plugin", "github.com/user/theme", "github.com/user/whole"},
		},
		{name: "of a parent", query: Query{Text: "chromium", Extends: crowbar}, want: []domain.Namespace{"github.com/user/plugin", "github.com/user/theme"}},
		{name: "of a type", query: Query{Text: "chromium", Extends: crowbar, ExtensionType: "theme"}, want: []domain.Namespace{"github.com/user/theme"}},
		{name: "by a word none has", query: Query{Text: "firefox", Extends: crowbar}},
		{name: "of a parent on another platform", query: Query{Text: "chromium", Extends: crowbar, OS: domain.OSWindowsAMD64}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := idx.Search(tc.query, now)
			require.NoError(t, err)

			assert.Equal(t, tc.want, namespacesIn(rows))
		})
	}
}

func namespacesIn(
	rows []Row,
) (namespaces []domain.Namespace) {
	for _, row := range rows {
		namespaces = append(namespaces, row.Namespace)
	}
	return namespaces
}
