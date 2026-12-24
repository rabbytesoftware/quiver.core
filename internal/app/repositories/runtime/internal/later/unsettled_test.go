package later_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestUnsettled_IsTakenByOneAndHeldUntilItIsReturned(
	t *testing.T,
) {
	u := later.Unsettled{}
	assert.False(t, u.Take("a/app@v1"))
	require.NoError(t, u.Of("a/app@v1"))
	u.Add("b/app@v1", assert.AnError)
	u.Add("a/app@v1", assert.AnError)
	assert.Equal(t, []domain.Namespace{"a/app@v1", "b/app@v1"}, u.All())
	require.ErrorIs(t, u.Of("a/app@v1"), assert.AnError)

	assert.True(t, u.Take("a/app@v1"))
	assert.False(t, u.Take("a/app@v1"))
	require.ErrorIs(t, u.Of("a/app@v1"), later.ErrTaken)
	assert.Equal(t, []domain.Namespace{"b/app@v1"}, u.All())
	u.Add("a/app@v1", assert.AnError)
	assert.False(t, u.Take("a/app@v1"), "somebody still settles it")

	u.Return("a/app@v1")
	require.ErrorIs(t, u.Of("a/app@v1"), assert.AnError)
	assert.True(t, u.Take("a/app@v1"))
	u.Return("a/app@v1")
	require.NoError(t, u.Of("a/app@v1"))
}
