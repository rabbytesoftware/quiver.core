package throttle_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
)

func TestAsked(
	t *testing.T,
) {
	now := time.Unix(1_000_000, 0).UTC()
	testCases := []struct {
		name    string
		status  int
		headers map[string]string
		wait    time.Duration
		isAsked bool
	}{
		{name: "fine", status: http.StatusOK, headers: map[string]string{"Retry-After": "5"}},
		{name: "broken", status: http.StatusBadGateway, headers: map[string]string{"Retry-After": "5"}},
		{name: "too many, in seconds", status: http.StatusTooManyRequests, headers: map[string]string{"Retry-After": "40"}, wait: 40 * time.Second, isAsked: true},
		{name: "too many, at a time", status: http.StatusTooManyRequests, headers: map[string]string{"Retry-After": now.Add(time.Minute).Format(http.TimeFormat)}, wait: time.Minute, isAsked: true},
		{name: "too many, at a time gone by", status: http.StatusTooManyRequests, headers: map[string]string{"Retry-After": now.Add(-time.Minute).Format(http.TimeFormat)}, isAsked: true},
		{name: "too many, no time", status: http.StatusTooManyRequests, isAsked: true},
		{name: "too many, nonsense", status: http.StatusTooManyRequests, headers: map[string]string{"Retry-After": "soon"}, isAsked: true},
		{name: "too many, budget used up", status: http.StatusTooManyRequests, headers: map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "1000090"}, wait: 90 * time.Second, isAsked: true},
		{name: "forbidden", status: http.StatusForbidden},
		{name: "forbidden, budget left", status: http.StatusForbidden, headers: map[string]string{"X-RateLimit-Remaining": "3", "X-RateLimit-Reset": "1000090"}},
		{name: "forbidden, in seconds", status: http.StatusForbidden, headers: map[string]string{"Retry-After": "40"}, wait: 40 * time.Second, isAsked: true},
		{name: "forbidden, budget used up", status: http.StatusForbidden, headers: map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "1000090"}, wait: 90 * time.Second, isAsked: true},
		{name: "forbidden, budget used up, no time", status: http.StatusForbidden, headers: map[string]string{"X-RateLimit-Remaining": "0"}, isAsked: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			wait, isAsked := throttle.Asked(tc.status, headersOf(tc.headers), now)

			assert.Equal(t, tc.wait, wait)
			assert.Equal(t, tc.isAsked, isAsked)
		})
	}
}

func headersOf(
	values map[string]string,
) http.Header {
	headers := http.Header{}
	for name, value := range values {
		headers.Set(name, value)
	}
	return headers
}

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
			waits := throttle.NewWaits(tc.shortest)
			for _, answer := range tc.answers {
				waits.Note("a.org", answer, start)
			}

			assert.Equal(t, tc.left, max(waits.Left(tc.asked, start.Add(tc.after)), 0))
		})
	}
}
