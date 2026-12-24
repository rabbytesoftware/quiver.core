package strategies

import (
	"sync"
	"time"
)

type grants struct {
	mu   sync.Mutex
	kept map[mapping]grant
}

func newGrants() *grants {
	return &grants{kept: make(map[mapping]grant)}
}

func (g *grants) keep(
	added mapping,
	granted grant,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.kept[added] = granted
}

func (g *grants) drop(
	added mapping,
) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.kept, added)
}

func (g *grants) madeAt(
	wanted []mapping,
	now time.Time,
) network {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, added := range wanted {
		granted, isKept := g.kept[added]
		if isKept && now.Before(granted.until) {
			return granted.network
		}
	}
	return network{}
}

func (g *grants) runs(
	added mapping,
	now time.Time,
	on network,
) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	granted, isKept := g.kept[added]
	return isKept && now.Before(granted.until) && granted.network == on
}
