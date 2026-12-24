package arrow_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestArrowService_ReadsParentsAndHeldManifestsFromItsStore(
	t *testing.T,
) {
	const crowbar = domain.Namespace("github.com/char2cs/crowbar")
	versions := []domain.Arrow{{Namespace: crowbar + "@stable"}}
	held := &domain.Arrow{Namespace: crowbar + "@v2"}
	store := &arrowStoreMocks.MockCQRS{}
	store.ParentVersionsFn = func(_ context.Context, parent domain.Namespace) ([]domain.Arrow, error) {
		assert.Equal(t, crowbar, parent)
		return versions, assert.AnError
	}
	store.HeldManifestFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, bool) {
		return held, ns == held.Namespace
	}
	store.VersionsFn = store.ParentVersionsFn
	cat := arrowRepo.NewTestable(store, newTestAsynxArrow(t), nil, nil)

	gotVersions, err := cat.ParentVersions(t.Context(), crowbar)
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, versions, gotVersions)

	gotVersions, err = cat.Versions(t.Context(), crowbar)
	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, versions, gotVersions)

	gotHeld, isHeld := cat.HeldManifest(t.Context(), held.Namespace)
	assert.True(t, isHeld)
	assert.Same(t, held, gotHeld)
}
