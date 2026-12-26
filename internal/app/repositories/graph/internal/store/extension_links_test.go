package store_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
)

const (
	parentRow      = "github.com/acme/server@stable"
	otherParentRow = "github.com/acme/server@v1.*"
	firstMod       = "github.com/acme/a-mod@stable"
	secondMod      = "github.com/acme/b-mod@stable"
)

func linkOf(
	extension string,
	parent string,
) store.ExtensionLinkRow {
	return store.ExtensionLinkRow{Extension: extension, Parent: parent}
}

func newExtensionLinks(
	t *testing.T,
	links ...store.ExtensionLinkRow,
) *store.ExtensionLinks {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	created, err := store.NewExtensionLinks(db)
	require.NoError(t, err)
	for _, link := range links {
		require.NoError(t, created.Save(context.Background(), link))
	}
	return created
}

func TestExtensionLinks_To(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		saved []store.ExtensionLinkRow
		want  []store.ExtensionLinkRow
	}{
		{"nobody extends it", nil, []store.ExtensionLinkRow{}},
		{
			"only those of the version asked for",
			[]store.ExtensionLinkRow{linkOf(secondMod, parentRow), linkOf(firstMod, parentRow), linkOf("github.com/acme/c-mod@stable", otherParentRow)},
			[]store.ExtensionLinkRow{linkOf(firstMod, parentRow), linkOf(secondMod, parentRow)},
		},
		{
			"a link saved again has moved",
			[]store.ExtensionLinkRow{linkOf(firstMod, otherParentRow), linkOf(firstMod, parentRow)},
			[]store.ExtensionLinkRow{linkOf(firstMod, parentRow)},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := newExtensionLinks(t, tc.saved...).To(context.Background(), parentRow)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestExtensionLinks_DeleteTakesOneAndMayFindNone(
	t *testing.T,
) {
	ctx := context.Background()
	links := newExtensionLinks(t, linkOf(firstMod, parentRow), linkOf(secondMod, parentRow))

	require.NoError(t, links.Delete(ctx, firstMod))
	require.NoError(t, links.Delete(ctx, firstMod))

	_, found, err := links.Of(ctx, firstMod)
	require.NoError(t, err)
	assert.False(t, found)
	kept, found, err := links.Of(ctx, secondMod)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, linkOf(secondMod, parentRow), kept)
}

func TestExtensionLinks_Rename(
	t *testing.T,
) {
	tests := map[string]struct {
		saved []store.ExtensionLinkRow
		want  store.ExtensionLinkRow
	}{
		"the new name is free":              {[]store.ExtensionLinkRow{linkOf(firstMod, parentRow)}, linkOf(secondMod, parentRow)},
		"a link was left to the new name":   {[]store.ExtensionLinkRow{linkOf(secondMod, otherParentRow), linkOf(firstMod, parentRow)}, linkOf(secondMod, parentRow)},
		"it was renamed before":             {[]store.ExtensionLinkRow{linkOf(secondMod, parentRow)}, linkOf(secondMod, parentRow)},
		"its parent has the name that goes": {[]store.ExtensionLinkRow{linkOf(otherParentRow, firstMod)}, linkOf(otherParentRow, secondMod)},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			links := newExtensionLinks(t, tc.saved...)

			require.NoError(t, links.Rename(t.Context(), firstMod, secondMod))
			require.NoError(t, links.Rename(t.Context(), secondMod, secondMod))

			_, isOldThere, err := links.Of(t.Context(), firstMod)
			require.NoError(t, err)
			got, _, err := links.Of(t.Context(), tc.want.Extension)
			require.NoError(t, err)
			assert.False(t, isOldThere)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestNewExtensionLinks_NeedsADatabase(
	t *testing.T,
) {
	_, err := store.NewExtensionLinks(nil)

	assert.Error(t, err)
}

func TestExtensionLinks_SayWhyTheyCannotBeRead(
	t *testing.T,
) {
	links := newExtensionLinks(t)
	over, cancel := context.WithCancel(context.Background())
	cancel()

	_, toErr := links.To(over, parentRow)
	_, _, ofErr := links.Of(over, firstMod)

	assert.ErrorIs(t, links.Save(over, linkOf(firstMod, parentRow)), context.Canceled)
	assert.ErrorIs(t, links.Rename(over, firstMod, secondMod), context.Canceled)
	assert.ErrorIs(t, links.Delete(over, firstMod), context.Canceled)
	assert.ErrorIs(t, toErr, context.Canceled)
	assert.ErrorIs(t, ofErr, context.Canceled)
}
