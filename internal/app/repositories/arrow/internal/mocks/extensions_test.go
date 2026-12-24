package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
)

func TestMockCQRS_KnowsNoArrow(
	t *testing.T,
) {
	store := &mocks.MockCQRS{}

	versions, err := store.Versions(t.Context(), "github.com/u/r")
	require.NoError(t, err)
	assert.Empty(t, versions)
	parents, err := store.ParentVersions(t.Context(), "github.com/u/r")
	require.NoError(t, err)
	assert.Empty(t, parents)
	_, held := store.HeldManifest(t.Context(), "github.com/u/r@v1")
	assert.False(t, held)
}
