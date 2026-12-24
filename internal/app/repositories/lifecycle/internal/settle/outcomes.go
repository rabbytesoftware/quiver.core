package settle

import (
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type outcomes struct {
	mu        sync.Mutex
	listeners map[domain.Namespace]chan error
}

func (o *outcomes) listen(
	ns domain.Namespace,
) (<-chan error, func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	settled := make(chan error, 1)
	o.listeners[ns] = settled
	return settled, func() { o.forget(ns, settled) }
}

func (o *outcomes) forget(
	ns domain.Namespace,
	settled chan error,
) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.listeners[ns] == settled {
		delete(o.listeners, ns)
	}
}

func (o *outcomes) publish(
	ns domain.Namespace,
	outcome error,
) {
	o.mu.Lock()
	defer o.mu.Unlock()
	settled, listened := o.listeners[ns]
	if !listened {
		return
	}
	delete(o.listeners, ns)
	settled <- outcome
}
