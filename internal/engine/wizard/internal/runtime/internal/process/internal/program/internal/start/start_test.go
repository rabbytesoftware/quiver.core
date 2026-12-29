package start

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOf_ALivingProcess_IsTheSameEachTime(
	t *testing.T,
) {
	own, nobody := int32(os.Getpid()), int32(math.MaxInt32)

	first, err := Of(context.Background(), []int32{own, nobody})
	require.NoError(t, err)
	second, err := Of(context.Background(), []int32{own})
	require.NoError(t, err)

	assert.True(t, IsSame(first[own], second[own]))
	assert.NotContains(t, first, nobody)
	assert.False(t, IsSame("", first[own]))
}
