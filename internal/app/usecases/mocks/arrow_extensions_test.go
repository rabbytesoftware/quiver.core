package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
)

func TestMockArrow_KnowsNoParentAndHoldsNothing(
	t *testing.T,
) {
	arrow := &mocks.MockArrow{}

	parents, err := arrow.ParentVersions(t.Context(), "github.com/u/r")
	require.NoError(t, err)
	assert.Empty(t, parents)
	versions, err := arrow.Versions(t.Context(), "github.com/u/r")
	require.NoError(t, err)
	assert.Empty(t, versions)
	_, held := arrow.HeldManifest(t.Context(), "github.com/u/r@v1")
	assert.False(t, held)
}
