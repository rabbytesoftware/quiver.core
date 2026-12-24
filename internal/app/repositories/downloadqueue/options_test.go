package downloadqueue

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestOptionsOf_TheClockIsTheSystemsUnlessOneIsHandedIn(
	t *testing.T,
) {
	at := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	now := func() time.Time { return at }
	noAlarm := func(
		time.Duration,
		func(),
	) (cancel func() bool) {
		return nil
	}

	handed := optionsOf([]Option{WithClock(now, noAlarm)})
	assert.Equal(t, at, handed.now())
	assert.Nil(t, handed.alarm(time.Hour, nil))

	system := optionsOf(nil)
	assert.False(t, system.now().IsZero())
	assert.True(t, system.alarm(time.Hour, nil)(), "it was set")
}
