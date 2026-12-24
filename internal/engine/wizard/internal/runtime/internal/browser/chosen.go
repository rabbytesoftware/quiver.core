package browser

import (
	"sync"
	"time"
)

const askedEvery = time.Minute

type chosen struct {
	find func() (person, bool)
	now  func() time.Time

	mu      sync.Mutex
	theirs  person
	askedAt time.Time
}

func (c *chosen) ask() person {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.answer()
}

func (c *chosen) recent() person {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.now().Sub(c.askedAt) >= askedEvery {
		return c.answer()
	}
	return c.theirs
}

func (c *chosen) answer() person {
	c.theirs, c.askedAt = nobody{}, c.now()
	if theirs, isKnown := c.find(); isKnown {
		c.theirs = theirs
	}
	return c.theirs
}
