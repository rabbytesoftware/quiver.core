package throttle

import (
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type Waits interface {
	Left(
		host string,
		now time.Time,
	) time.Duration

	Note(
		host string,
		answer error,
		now time.Time,
	)
}

type waits struct {
	shortest time.Duration
	mu       sync.Mutex
	until    map[string]time.Time
}

func NewWaits(
	shortest time.Duration,
) Waits {
	return &waits{shortest: shortest, until: map[string]time.Time{}}
}

func (w *waits) Left(
	host string,
	now time.Time,
) time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.until[host].Sub(now)
}

func (w *waits) Note(
	host string,
	answer error,
	now time.Time,
) {
	wait, isAsked := AskedIn(answer)
	if !isAsked {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	end := now.Add(max(wait, w.shortest))
	if end.After(w.until[host]) {
		w.until[host] = end
	}
}

func AskedIn(
	answer error,
) (wait time.Duration, isAsked bool) {
	var refusal interface{ AskedWait() time.Duration }
	if !errors.As(answer, &refusal) {
		return 0, false
	}
	return refusal.AskedWait(), true
}

func Asked(
	status int,
	headers http.Header,
	now time.Time,
) (wait time.Duration, isAsked bool) {
	wait, isNamed := named(headers, now)
	if status == http.StatusTooManyRequests {
		return wait, true
	}
	if status != http.StatusForbidden {
		return 0, false
	}
	return wait, isNamed || headers.Get("X-RateLimit-Remaining") == "0"
}

func named(
	headers http.Header,
	now time.Time,
) (time.Duration, bool) {
	raw := headers.Get("Retry-After")
	if seconds, err := strconv.Atoi(raw); err == nil {
		return max(time.Duration(seconds)*time.Second, 0), true
	}
	if at, err := http.ParseTime(raw); err == nil {
		return max(at.Sub(now), 0), true
	}
	if raw != "" || headers.Get("X-RateLimit-Remaining") != "0" {
		return 0, false
	}
	reset, err := strconv.ParseInt(headers.Get("X-RateLimit-Reset"), 10, 64)
	if err != nil {
		return 0, false
	}
	return max(time.Unix(reset, 0).Sub(now), 0), true
}
