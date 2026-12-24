package vault

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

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
		require.NoError(t, idx.upsert(ns, ManifestFile{Filename: "ARROW.md"}, meta, now, testIndexTTL))
	}
	testCases := []struct {
		name  string
		query IndexQuery
		want  []domain.Namespace
	}{
		{
			name:  "every arrow",
			query: IndexQuery{Text: "chromium"},
			want:  []domain.Namespace{"github.com/user/forked", "github.com/user/plugin", "github.com/user/theme", "github.com/user/whole"},
		},
		{name: "of a parent", query: IndexQuery{Text: "chromium", Extends: crowbar}, want: []domain.Namespace{"github.com/user/plugin", "github.com/user/theme"}},
		{name: "of a type", query: IndexQuery{Text: "chromium", Extends: crowbar, ExtensionType: "theme"}, want: []domain.Namespace{"github.com/user/theme"}},
		{name: "by a word none has", query: IndexQuery{Text: "firefox", Extends: crowbar}},
		{name: "of a parent on another platform", query: IndexQuery{Text: "chromium", Extends: crowbar, OS: domain.OSWindowsAMD64}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := idx.search(tc.query, now)
			require.NoError(t, err)

			assert.Equal(t, tc.want, namespacesIn(rows))
		})
	}
}

func namespacesIn(
	rows []IndexRow,
) (namespaces []domain.Namespace) {
	for _, row := range rows {
		namespaces = append(namespaces, row.Namespace)
	}
	return namespaces
}
