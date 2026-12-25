package resolvers

import (
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"
)

type waits struct {
	mu    sync.Mutex
	until map[string]time.Time
}

func (w *waits) stillAsked(
	address string,
	now time.Time,
) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	left := w.until[hostOf(address)].Sub(now)
	if left <= 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", &HostBusyError{RetryAfter: left}, address)
}

func (w *waits) note(
	address string,
	answer error,
	now time.Time,
) {
	var busy *HostBusyError
	if !errors.As(answer, &busy) {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.until == nil {
		w.until = map[string]time.Time{}
	}
	host, end := hostOf(address), now.Add(busy.RetryAfter)
	if end.After(w.until[host]) {
		w.until[host] = end
	}
}

func hostOf(
	address string,
) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return address
	}
	return parsed.Host
}
