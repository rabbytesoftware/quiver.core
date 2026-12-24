package goodbye

import (
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type List struct {
	mu     sync.Mutex
	arrows []domain.Namespace
}

func (l *List) Add(
	ns domain.Namespace,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.arrows = append(l.arrows, ns)
}

func (l *List) Take() []domain.Namespace {
	l.mu.Lock()
	defer l.mu.Unlock()
	arrows := l.arrows
	l.arrows = nil
	return arrows
}
