package throttle_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
)

type refusal time.Duration

func (r refusal) Error() string {
	return "wait"
}

func (r refusal) AskedWait() time.Duration {
	return time.Duration(r)
}

func TestWaits(
	t *testing.T,
) {
	const wait = 40 * time.Second
	start := time.Unix(1_000_000, 0)
	testCases := []struct {
		name     string
		shortest time.Duration
		answers  []error
		asked    string
		after    time.Duration
		left     time.Duration
	}{
		{name: "at once", answers: []error{refusal(wait)}, asked: "a.org", left: wait},
		{name: "wrapped", answers: []error{fmt.Errorf("fetch: %w", refusal(wait))}, asked: "a.org", left: wait},
		{name: "a moment before the end", answers: []error{refusal(wait)}, asked: "a.org", after: wait - 1, left: 1},
		{name: "after the wait", answers: []error{refusal(wait)}, asked: "a.org", after: wait},
		{name: "the longest counts", answers: []error{refusal(1), refusal(wait), refusal(0)}, asked: "a.org", left: wait},
		{name: "never less than the shortest", shortest: time.Minute, answers: []error{refusal(0)}, asked: "a.org", left: time.Minute},
		{name: "more than the shortest", shortest: time.Second, answers: []error{refusal(wait)}, asked: "a.org", left: wait},
		{name: "another host", answers: []error{refusal(wait)}, asked: "b.org"},
		{name: "another failure", shortest: time.Minute, answers: []error{errors.New("reset")}, asked: "a.org"},
		{name: "no failure", shortest: time.Minute, answers: []error{nil}, asked: "a.org"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			waits := &throttle.Waits{Shortest: tc.shortest}
			for _, answer := range tc.answers {
				waits.Note("a.org", answer, start)
			}

			assert.Equal(t, tc.left, max(waits.Left(tc.asked, start.Add(tc.after)), 0))
		})
	}
}
