package mocks_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
)

func TestMockOwnRow_RemembersWhatItFollows(
	t *testing.T,
) {
	own := &mocks.MockOwnRow{Own: "github.com/u/core", FollowErr: assert.AnError}

	assert.True(t, own.IsOwn("github.com/u/core@stable"))
	assert.False(t, own.IsOwn("github.com/u/other@stable"))
	assert.False(t, (&mocks.MockOwnRow{}).IsOwn(""))
	goBack, err := own.Follow(t.Context(), "beta")
	assert.ErrorIs(t, err, assert.AnError)
	assert.NoError(t, goBack(t.Context()))
	assert.Equal(t, 1, own.WentBack)
	assert.Equal(t, []string{"beta"}, own.Followed)
}
