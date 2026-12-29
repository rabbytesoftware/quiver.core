package arrow_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestListChannels_DelegatesToManifold(
	t *testing.T,
) {
	m := &mocks.Manifold{
		ListChannelsResult: []manifold.ChannelInfo{
			{Name: "stable", Kind: "ordered", Latest: "v1.0.0", Count: 1, Members: []string{"v1.0.0"}},
			{Name: "main", Kind: "pointer", Latest: "main"},
		},
	}
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t), nil, m)

	got, err := cat.ListChannels(context.Background(), testNs())
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "stable", got[0].Name)
	assert.Equal(t, "ordered", got[0].Kind)
	assert.Equal(t, "v1.0.0", got[0].Latest)
	assert.Equal(t, 1, got[0].Count)
	assert.Equal(t, []string{"v1.0.0"}, got[0].Members)
	assert.Equal(t, "main", got[1].Name)
	assert.Equal(t, "pointer", got[1].Kind)
}

func TestListChannels_AHeldListIsServedWithoutAskingTheHost(
	t *testing.T,
) {
	m := &mocks.Manifold{ListChannelsErr: errors.New("host unreachable")}
	store := &arrowStoreMocks.MockCQRS{
		HeldChannelsFn: func(context.Context, domain.Namespace) ([]manifold.ChannelInfo, bool) {
			return []manifold.ChannelInfo{{Name: "stable", Kind: "ordered", Latest: "v2.0.0"}}, true
		},
	}
	cat := arrowRepo.NewTestable(store, newTestAsynxArrow(t), nil, m)

	got, err := cat.ListChannels(context.Background(), testNs())

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "v2.0.0", got[0].Latest)
}

func TestListChannels_ManifoldError_Propagates(
	t *testing.T,
) {
	wantErr := errors.New("list tags: connection refused")
	m := &mocks.Manifold{ListChannelsErr: wantErr}
	cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t), nil, m)

	_, err := cat.ListChannels(context.Background(), testNs())
	require.ErrorIs(t, err, wantErr)
}

func TestListChannels_OnlyARepositoryThatIsNotThereIsNotFound(
	t *testing.T,
) {
	for want, failure := range map[bool]error{true: manifoldresolver.ErrNotFound, false: errors.New("host unreachable")} {
		cat := arrowRepo.NewTestable(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t), nil, &mocks.Manifold{ListChannelsErr: failure})

		_, err := cat.ListChannels(t.Context(), testNs())

		require.ErrorIs(t, err, failure)
		assert.Equal(t, want, errors.Is(err, apperrors.ErrNotFound))
	}
}
