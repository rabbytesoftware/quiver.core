package throttle

import (
	"errors"
	"sync"
	"time"
)

type Waits struct {
	Shortest time.Duration
	mu       sync.Mutex
	until    map[string]time.Time
}

func (w *Waits) Left(
	host string,
	now time.Time,
) time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.until[host].Sub(now)
}

func (w *Waits) Note(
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
	if w.until == nil {
		w.until = map[string]time.Time{}
	}
	end := now.Add(max(wait, w.Shortest))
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
