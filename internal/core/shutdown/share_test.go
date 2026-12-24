package shutdown_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

func TestShare_IsAPartOfWhatIsLeft(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()

		part, release := shutdown.Share(ctx, 4)
		defer release()
		deadline, bounded := part.Deadline()

		require.True(t, bounded)
		assert.Equal(t, 2500*time.Millisecond, time.Until(deadline))
	})
}

func TestShare_OfNoDeadlineIsUnbounded(
	t *testing.T,
) {
	part, release := shutdown.Share(t.Context(), 4)
	_, bounded := part.Deadline()

	assert.False(t, bounded)
	require.NoError(t, part.Err())
	release()
	assert.ErrorIs(t, part.Err(), context.Canceled)
}

func TestShare_OfNothingIsOver(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	part, release := shutdown.Share(ctx, 4)
	defer release()

	assert.ErrorIs(t, part.Err(), context.Canceled)
}
