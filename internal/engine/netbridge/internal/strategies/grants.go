package strategies

import (
	"sync"
	"time"
)

type grants struct {
	mu    sync.Mutex
	until map[mapping]time.Time
}

func newGrants() *grants {
	return &grants{until: make(map[mapping]time.Time)}
}

func (g *grants) keep(
	added mapping,
	until time.Time,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.until[added] = until
}

func (g *grants) drop(
	added mapping,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.until, added)
}

func (g *grants) runs(
	added mapping,
	now time.Time,
) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return now.Before(g.until[added])
}
