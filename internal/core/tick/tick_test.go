package tick_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

func TestPause_LastsAsLongAsAskedOrUntilTheEnd(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		start := time.Now()
		assert.True(t, tick.Pause(t.Context(), time.Minute))
		assert.Equal(t, time.Minute, time.Since(start))

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		assert.False(t, tick.Pause(ctx, time.Minute))
		assert.Equal(t, time.Minute+time.Second, time.Since(start))

		assert.False(t, tick.Pause(ctx, 0), "the end counts more than a length that is over")
	})
}
