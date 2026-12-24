package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockGraph_KnowsNoVersions(
	t *testing.T,
) {
	graph := &mocks.MockGraph{}

	dependents, err := graph.VersionDependents(context.Background(), "github.com/u/r@stable")

	require.NoError(t, err)
	assert.Empty(t, dependents)
	assert.Empty(t, graph.Declared(&domain.Arrow{}))
}
