//go:build darwin || linux

package process

import (
	"context"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMembersOf_AForkingShell_ListsTheShellAndItsChild(
	t *testing.T,
) {
	_, leader, child := startForkingShellProcess(t, context.Background(), 5*time.Second)

	members, err := membersOf(context.Background(), leader)

	require.NoError(t, err)
	assert.ElementsMatch(t, []int{leader, child}, members)
}

func TestAnyRuns_FollowsTheWholeGroup(
	t *testing.T,
) {
	ctx := context.Background()
	proc, leader, child := startForkingShellProcess(t, ctx, 5*time.Second)
	require.True(t, anyRuns(ctx, leader, []int{leader, child}))

	require.NoError(t, syscall.Kill(-leader, syscall.SIGKILL))
	<-proc.Done()

	assert.False(t, anyRuns(ctx, leader, []int{leader}))
}
