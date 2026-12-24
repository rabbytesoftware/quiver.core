package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestMockResting_IsAtRestUnlessToldOtherwise(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/u/r@stable")
	resting := &mocks.MockResting{}

	letBack := resting.LeaveApps(t.Context(), ns)
	assert.Equal(t, []domain.Namespace{ns}, resting.LeftAlone)
	letBack()
	assert.Empty(t, resting.LeftAlone)
	isAtRest, err := resting.IsAtRest(t.Context(), ns)
	require.NoError(t, err)
	assert.True(t, isAtRest)
	require.NoError(t, resting.AwaitRest(t.Context(), ns))

	resting.IsAtRestFn = func(context.Context, domain.Namespace) (bool, error) { return false, assert.AnError }
	resting.AwaitRestFn = func(context.Context, domain.Namespace) error { return assert.AnError }
	_, err = resting.IsAtRest(t.Context(), ns)
	assert.ErrorIs(t, err, assert.AnError)
	assert.ErrorIs(t, resting.AwaitRest(t.Context(), ns), assert.AnError)
}
