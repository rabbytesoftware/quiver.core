package counting

import "sync"

type Counters struct {
	mu    sync.Mutex
	tally Tally
}

func (c *Counters) Add(
	verified bool,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if verified {
		c.tally.Verified++
		return
	}
	c.tally.Skipped++
}

func (c *Counters) Reached(
	goal int,
) bool {
	if goal <= 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tally.Verified >= goal
}

func (c *Counters) Read() Tally {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tally
}
