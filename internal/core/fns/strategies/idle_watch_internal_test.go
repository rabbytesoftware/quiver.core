package strategies

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestWatchIdle(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		watched, watch := watchIdle(t.Context(), time.Minute)
		<-time.After(time.Minute - 1)
		watch.alive()
		<-time.After(time.Minute - 1)
		assert.NoError(t, watched.Err())

		<-watched.Done()
		assert.ErrorIs(t, context.Cause(watched), ErrStalled)
		watch.stop()
	})
}

func TestWatchIdle_Stopped_EndsWithoutAStall(
	t *testing.T,
) {
	watched, watch := watchIdle(t.Context(), time.Minute)

	watch.stop()

	assert.ErrorIs(t, context.Cause(watched), context.Canceled)
}
