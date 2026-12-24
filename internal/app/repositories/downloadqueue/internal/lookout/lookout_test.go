package lookout_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/lookout"
)

type alarms struct {
	lengths   []time.Duration
	ring      func()
	cancelled int
}

func (a *alarms) set(
	length time.Duration,
	ring func(),
) (cancel func() bool) {
	a.lengths = append(a.lengths, length)
	a.ring = ring
	return func() bool {
		a.cancelled++
		return true
	}
}

func TestLookout_LooksAgainAsLongAsItGoesOn(
	t *testing.T,
) {
	set, answers := &alarms{}, []bool{true, false}
	watch := lookout.New(time.Second, set.set, func() bool {
		goesOn := answers[0]
		answers = answers[1:]
		return goesOn
	})

	watch.Begin()
	watch.Begin()
	assert.Len(t, set.lengths, 1, "one alarm at a time")
	set.ring()
	assert.Len(t, set.lengths, 2)
	set.ring()
	assert.Len(t, set.lengths, 2, "nothing goes on any more")
	watch.Begin()

	assert.Equal(t, []time.Duration{time.Second, time.Second, time.Second}, set.lengths)
	assert.Empty(t, answers)
}

func TestLookout_Stopped_SetsNoAlarm(
	t *testing.T,
) {
	set := &alarms{}
	watch := lookout.New(time.Second, set.set, func() bool { return true })
	watch.Begin()

	watch.Stop()
	watch.Begin()
	set.ring()

	assert.Equal(t, 1, set.cancelled)
	assert.Len(t, set.lengths, 1)
	lookout.New(time.Second, set.set, nil).Stop()
	assert.Equal(t, 1, set.cancelled)
}
