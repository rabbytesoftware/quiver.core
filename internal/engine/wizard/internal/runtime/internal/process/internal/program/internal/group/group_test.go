package group

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnyRuns_NobodyHasThePID_IsFalse(
	t *testing.T,
) {
	const nobody = int32(math.MaxInt32)

	members, err := MembersOf(context.Background(), nobody)

	require.NoError(t, err)
	assert.Equal(t, []int32{nobody}, members)
	assert.False(t, AnyRuns(context.Background(), nobody, members))
}
