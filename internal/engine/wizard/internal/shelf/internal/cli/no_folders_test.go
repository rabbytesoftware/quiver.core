package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/internal/models"
)

func TestNoFolders(
	t *testing.T,
) {
	claimed, err := NoFolders{}.ClaimedFolders(models.Layout{}, models.Claim{})

	require.NoError(t, err)
	assert.Empty(t, claimed)
	require.NoError(t, NoFolders{}.TakeDown(t.Context(), "/anywhere"))
	assert.NoError(t, NoFolders{}.PutBack(t.Context(), "/anywhere"))
}
