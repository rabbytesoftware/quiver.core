package advance_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestInstalledManifest_IsTheOneOnTheRow_WithTheFileThatIsCached(
	t *testing.T,
) {
	h := newGitHost(t)

	installed, err := h.InstalledManifest(t.Context(), rollingNs())

	require.NoError(t, err)
	assert.Equal(t, "Old", installed.Arrow.Name)
	assert.Equal(t, rollingNs(), installed.Arrow.Namespace)
	assert.Equal(t, []byte("c1"), installed.Raw)
	assert.Equal(t, "arrow.yaml", installed.Filename)
	assert.Equal(t, installedRelease, installed.Release)
	assert.Empty(t, h.asked, "the host has no part in it")
}

func TestInstalledManifest_ARowThatIsGone_IsAFailure(
	t *testing.T,
) {
	cat := newTestable(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t), &mocks.Vault{}, &mocks.Manifold{})

	_, err := cat.InstalledManifest(t.Context(), rollingNs())

	require.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestStageTarget_AManifestWithoutItsFile_LeavesNoneOfAnotherVersion(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	seedSelectorRow(t, axArrow, rollingNs(), domain.SelectorPointerChannel, domain.Resolved{Ref: "nightly-latest", Commit: "c1"})
	files := &mocks.Vault{}
	store := &arrowStoreMocks.MockCQRS{
		CachedAtCommitFn: func(context.Context, domain.Namespace, domain.Available) (*domain.Arrow, vault.ManifestFile, bool) {
			return nil, vault.ManifestFile{}, false
		},
	}
	cat := newTestable(store, axArrow, files, &mocks.Manifold{})
	installed, err := cat.InstalledManifest(t.Context(), rollingNs())
	require.NoError(t, err)

	_, err = cat.StageTarget(t.Context(), rollingNs(), installed)

	require.NoError(t, err)
	assert.Equal(t, []string{"delete " + rollingNs().String()}, files.ArrowOps)
}
