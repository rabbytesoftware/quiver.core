package process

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
	ctx := context.Background()

	members, err := membersOf(ctx, os.Getpid())

	require.NoError(t, err)
	assert.Equal(t, []int{os.Getpid()}, members)
	assert.True(t, anyRuns(ctx, os.Getpid(), members))
	assert.False(t, anyRuns(ctx, os.Getpid(), nil))
}
