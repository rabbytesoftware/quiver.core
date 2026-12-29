package forgotten

import (
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Forgotten interface {
	Of(
		ns domain.Namespace,
	) <-chan struct{}
	Tell(
		ns domain.Namespace,
	)
}

type forgotten struct {
	mu   sync.Mutex
	gone map[domain.Namespace]chan struct{}
}

func New() Forgotten {
	return &forgotten{gone: make(map[domain.Namespace]chan struct{})}
}

func (f *forgotten) Of(
	ns domain.Namespace,
) <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone[ns] == nil {
		f.gone[ns] = make(chan struct{})
	}
	return f.gone[ns]
}

func (f *forgotten) Tell(
	ns domain.Namespace,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone[ns] == nil {
		return
	}
	close(f.gone[ns])
	delete(f.gone, ns)
}
