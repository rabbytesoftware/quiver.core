package discovery

import (
	"errors"
	"sync"
	"time"

	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

type counters struct {
	mu    sync.Mutex
	tally tally
}

func newCounters() *counters {
	return &counters{tally: tally{waits: map[string]time.Duration{}}}
}

func (c *counters) add(
	host string,
	err error,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		c.tally.verified++
		return
	}
	c.tally.skipped++
	var busy *manifoldresolver.HostBusyError
	if !errors.As(err, &busy) {
		return
	}
	c.tally.waits[host] = max(c.tally.waits[host], busy.RetryAfter)
}

func (c *counters) skipIfBusy(
	host string,
) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, isBusy := c.tally.waits[host]
	if isBusy {
		c.tally.skipped++
	}
	return isBusy
}

func (c *counters) reached(
	goal int,
) bool {
	if goal <= 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tally.verified >= goal
}

func (c *counters) read() tally {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tally
}
