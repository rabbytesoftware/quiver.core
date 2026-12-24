package jobrunner

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPartOf_LeavesTimeForWhatStopsAfterIt(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()

		waiting, done := partOf(ctx)
		defer done()

		deadline, bounded := waiting.Deadline()
		require.True(t, bounded)
		assert.Equal(t, 5*time.Second, time.Until(deadline))
	})
}

func TestPartOf_ACallerWithoutADeadline_IsNotCutShort(
	t *testing.T,
) {
	waiting, done := partOf(t.Context())
	defer done()

	_, bounded := waiting.Deadline()

	assert.False(t, bounded)
}
