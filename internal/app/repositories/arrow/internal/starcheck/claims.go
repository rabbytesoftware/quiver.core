package starcheck

import (
	"context"
	"sync"
)

type claims struct {
	mu      sync.Mutex
	held    map[string]struct{}
	stopped bool
	running sync.WaitGroup
}

func newClaims() *claims {
	return &claims{held: make(map[string]struct{})}
}

func (c *claims) take(
	repository string,
) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, held := c.held[repository]
	if held || c.stopped {
		return false
	}
	c.held[repository] = struct{}{}
	c.running.Add(1)
	return true
}

func (c *claims) release(
	repository string,
) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.held, repository)
	c.running.Done()
}

func (c *claims) stop(
	ctx context.Context,
) {
	c.refuse()

	ended := make(chan struct{})
	go func() {
		defer close(ended)
		c.running.Wait()
	}()

	select {
	case <-ended:
	case <-ctx.Done():
	}
}

func (c *claims) refuse() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.stopped = true
}
