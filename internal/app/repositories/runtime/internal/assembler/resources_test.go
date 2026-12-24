package assembler

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestResources_WorkDirComesFromTheVaultIfThereIsOne(
	t *testing.T,
) {
	none, err := resources{}.workDir(t.Context(), "github.com/acme/app@v1")
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = resources{vault: &mocks.Vault{WorkDirErr: vault.ErrWorkDirCollision}}.workDir(t.Context(), "github.com/acme/app@v1")
	assert.ErrorIs(t, err, vault.ErrWorkDirCollision)
}
