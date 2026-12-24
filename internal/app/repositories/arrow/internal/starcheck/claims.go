package starcheck

import "sync"

type claims struct {
	mu   sync.Mutex
	held map[string]struct{}
}

func newClaims() *claims {
	return &claims{held: make(map[string]struct{})}
}

func (c *claims) take(
	repository string,
) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, held := c.held[repository]; held {
		return false
	}
	c.held[repository] = struct{}{}
	return true
}

func (c *claims) release(
	repository string,
) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.held, repository)
}
