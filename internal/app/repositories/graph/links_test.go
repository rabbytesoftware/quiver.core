package graph_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	serverRow = domain.Namespace("github.com/acme/server@stable")
	mapsRow   = domain.Namespace("github.com/acme/maps@stable")
	skinsRow  = domain.Namespace("github.com/acme/skins@stable")
)

func newLinkedGraph(
	t *testing.T,
	extensions ...domain.Namespace,
) graph.Graph {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	links, err := graph.NewLinks(db)
	require.NoError(t, err)
	linked, err := graph.New(db, testOS, nil, links)
	require.NoError(t, err)
	for _, extension := range extensions {
		require.NoError(t, linked.LinkExtension(context.Background(), extension, serverRow))
	}
	return linked
}

func TestExtensions_AreFoundFromBothSides(
	t *testing.T,
) {
	ctx := context.Background()
	linked := newLinkedGraph(t, skinsRow, mapsRow)

	extensions, err := linked.ExtensionsOf(ctx, serverRow)
	require.NoError(t, err)
	parent, found, err := linked.ParentOf(ctx, mapsRow)
	require.NoError(t, err)

	assert.Equal(t, []domain.Namespace{mapsRow, skinsRow}, extensions)
	assert.True(t, found)
	assert.Equal(t, serverRow, parent)
}

func TestExtensions_AreNotDependents(
	t *testing.T,
) {
	ctx := context.Background()
	linked := newLinkedGraph(t, mapsRow)

	dependents, err := linked.GetDependents(ctx, serverRow)
	require.NoError(t, err)

	assert.Empty(t, dependents)
}

func TestExtensions_StayLinkedWhenEitherManifestIsWrittenAgain(
	t *testing.T,
) {
	ctx := context.Background()
	linked := newLinkedGraph(t, mapsRow)

	require.NoError(t, linked.SyncDependencies(ctx, serverRow, arrowWithTools(serverRow, skinsRow)))
	require.NoError(t, linked.SyncDependencies(ctx, mapsRow, arrowWithTools(mapsRow)))
	extensions, err := linked.ExtensionsOf(ctx, serverRow)

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{mapsRow}, extensions)
}

func TestExtensions_AnUnlinkedOneHasNoParent(
	t *testing.T,
) {
	ctx := context.Background()
	linked := newLinkedGraph(t, mapsRow)

	require.NoError(t, linked.UnlinkExtension(ctx, mapsRow))
	parent, found, err := linked.ParentOf(ctx, mapsRow)
	require.NoError(t, err)
	extensions, err := linked.ExtensionsOf(ctx, serverRow)
	require.NoError(t, err)

	assert.False(t, found)
	assert.Empty(t, parent)
	assert.Empty(t, extensions)
}

func TestExtensions_NameTheRowThatCouldNotBeRead(
	t *testing.T,
) {
	linked := newLinkedGraph(t)
	over, cancel := context.WithCancel(context.Background())
	cancel()

	_, extensionsErr := linked.ExtensionsOf(over, serverRow)
	_, _, parentErr := linked.ParentOf(over, mapsRow)

	assert.ErrorContains(t, linked.LinkExtension(over, mapsRow, serverRow), "link github.com/acme/maps@stable")
	assert.ErrorContains(t, linked.UnlinkExtension(over, mapsRow), "unlink github.com/acme/maps@stable")
	assert.ErrorContains(t, linked.RenameLinked(over, serverRow, mapsRow), "links of github.com/acme/server@stable")
	assert.ErrorContains(t, extensionsErr, "extensions of github.com/acme/server@stable")
	assert.ErrorContains(t, parentErr, "parent of github.com/acme/maps@stable")
}

func TestExtensions_FollowANameThatIsSwitched(
	t *testing.T,
) {
	const grand = domain.Namespace("github.com/acme/grand@stable")
	ctx, nightly := t.Context(), serverRow.WithRef("nightly")
	linked := newLinkedGraph(t, mapsRow, skinsRow)
	require.NoError(t, linked.LinkExtension(ctx, serverRow, grand))

	for range 2 {
		require.NoError(t, linked.RenameLinked(ctx, serverRow, nightly))
	}

	extensions, err := linked.ExtensionsOf(ctx, nightly)
	require.NoError(t, err)
	parent, found, err := linked.ParentOf(ctx, nightly)
	require.NoError(t, err)
	left, err := linked.ExtensionsOf(ctx, serverRow)
	require.NoError(t, err)
	_, isLeft, err := linked.ParentOf(ctx, serverRow)
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{mapsRow, skinsRow}, extensions)
	assert.Equal(t, grand, parent)
	assert.True(t, found)
	assert.Empty(t, left)
	assert.False(t, isLeft)
}
