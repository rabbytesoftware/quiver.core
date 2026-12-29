package group

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnyRuns_OnlyTheProgramItselfCounts(
	t *testing.T,
) {
	ctx, own := context.Background(), int32(os.Getpid())

	members, err := MembersOf(ctx, own)

	require.NoError(t, err)
	assert.Equal(t, []int32{own}, members)
	assert.True(t, AnyRuns(ctx, own, members))
	assert.False(t, AnyRuns(ctx, own, nil))
}
