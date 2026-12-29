package resolvers

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
)

func TestStillAsked(
	t *testing.T,
) {
	const wait = 40 * time.Second
	busy := fmt.Errorf("fetch: %w", &HostBusyError{RetryAfter: wait})
	testCases := []struct {
		name   string
		answer error
		asked  string
		after  time.Duration
		left   time.Duration
	}{
		{name: "at once", answer: busy, asked: "https://raw.example.org/a", left: wait},
		{name: "another file, a moment before the end", answer: busy, asked: "https://raw.example.org/b", after: wait - 1, left: 1},
		{name: "after the wait", answer: busy, asked: "https://raw.example.org/a", after: wait},
		{name: "another host", answer: busy, asked: "https://other.example.org/a"},
		{name: "any other failure", answer: errors.New("reset"), asked: "https://raw.example.org/a"},
		{name: "no time named", answer: &HostBusyError{}, asked: "https://raw.example.org/a"},
		{name: "no address", answer: busy, asked: ":"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			start := time.Unix(1_000_000, 0)
			w := throttle.NewWaits(0)
			w.Note(hostOf("https://raw.example.org/a"), tc.answer, start)

			assert.Equal(t, tc.left, leftOf(StillAsked(w, tc.asked, start.Add(tc.after))))
		})
	}
}

func TestStillAsked_TheLongestWaitCounts(
	t *testing.T,
) {
	const address = "https://raw.example.org/a"
	start := time.Unix(1_000_000, 0)
	w := throttle.NewWaits(0)
	for _, wait := range []time.Duration{time.Second, time.Minute, 0} {
		w.Note(hostOf(address), &HostBusyError{RetryAfter: wait}, start)
	}

	assert.Equal(t, time.Minute, leftOf(StillAsked(w, address, start)))
}

func leftOf(
	answer error,
) time.Duration {
	var busy *HostBusyError
	if !errors.As(answer, &busy) {
		return 0
	}
	return busy.RetryAfter
}
