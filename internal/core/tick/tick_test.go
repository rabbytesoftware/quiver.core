package tick_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
)

func TestAwait_SaysWhetherToGoOn(
	t *testing.T,
) {
	ended, end := context.WithCancel(t.Context())
	end()
	ticked := make(chan time.Time)
	close(ticked)
	tests := map[string]struct {
		ctx   context.Context
		ticks <-chan time.Time
		want  bool
	}{
		"a tick":                  {t.Context(), ticked, true},
		"the end":                 {ended, nil, false},
		"a tick and the end both": {ended, ticked, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, tick.Await(tc.ctx, tc.ticks))
		})
	}
}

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
	})
}
