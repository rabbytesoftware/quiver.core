package assemblerinternal

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type namedWorkDirs struct {
	mocks.Vault
}

func (n *namedWorkDirs) WorkDirPath(
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	return "/work/" + string(ns), nil
}

func TestUnmadeWorkDirs_NamesTheFolderWithoutMakingIt(
	t *testing.T,
) {
	unmade := unmadeWorkDirs{Vault: &namedWorkDirs{Vault: mocks.Vault{WorkDirErr: vault.ErrWorkDirCollision}}}

	path, err := unmade.WorkDir(t.Context(), "github.com/acme/app@v1")

	require.NoError(t, err)
	assert.Equal(t, "/work/github.com/acme/app@v1", path)
}
