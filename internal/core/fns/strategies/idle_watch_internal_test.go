package strategies

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
)

type keptTimer struct {
	limits    []time.Duration
	then      func()
	isStopped bool
}

func (k *keptTimer) after(
	limit time.Duration,
	then func(),
) config.Timer {
	k.limits = append(k.limits, limit)
	k.then = then
	return k
}

func (k *keptTimer) Reset(
	limit time.Duration,
) bool {
	k.limits = append(k.limits, limit)
	return true
}

func (k *keptTimer) Stop() bool {
	k.isStopped = true
	return true
}

func TestWatchIdle(
	t *testing.T,
) {
	timer := &keptTimer{}
	watched, watch := watchIdle(t.Context(), time.Minute, timer.after)

	watch.alive()
	assert.NoError(t, watched.Err())
	assert.Equal(t, []time.Duration{time.Minute, time.Minute}, timer.limits)

	timer.then()
	assert.ErrorIs(t, context.Cause(watched), ErrStalled)
	watch.stop()
}

func TestWatchIdle_Stopped_EndsWithoutAStall(
	t *testing.T,
) {
	timer := &keptTimer{}
	watched, watch := watchIdle(t.Context(), time.Minute, timer.after)

	watch.stop()

	assert.True(t, timer.isStopped)
	assert.ErrorIs(t, context.Cause(watched), context.Canceled)
}
