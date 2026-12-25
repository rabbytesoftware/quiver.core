package turn

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTurns_WhoeverGivesUp_WaitsNoLonger(
	t *testing.T,
) {
	synctest.Test(t, checkGivingUp)
}

func checkGivingUp(
	t *testing.T,
) {
	turns := New()
	left, leave := context.WithCancel(t.Context())
	answered := make(chan error, 1)
	waitForTheTurn := func() {
		answered <- turns.Take(left, "a", func() error { return assert.AnError })
	}

	require.NoError(t, turns.Take(t.Context(), "a", func() error {
		go waitForTheTurn()
		synctest.Wait()
		leave()
		assert.ErrorIs(t, <-answered, context.Canceled)
		return nil
	}))
	assert.Empty(t, turns.turns, "a waiter that gave up leaves nothing")
}

func TestTurns_AfterManyJobs_NoTurnIsLeft(
	t *testing.T,
) {
	turns := New()
	for job := range 100 {
		require.NoError(t, turns.Take(t.Context(), strconv.Itoa(job), func() error { return nil }))
	}

	assert.Empty(t, turns.turns)
}
