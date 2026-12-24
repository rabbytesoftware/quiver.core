package later

import "sync"

type List[T any] struct {
	mu    sync.Mutex
	items []T
}

func (l *List[T]) Add(
	item T,
) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = append(l.items, item)
}

func (l *List[T]) Take() []T {
	l.mu.Lock()
	defer l.mu.Unlock()
	items := l.items
	l.items = nil
	return items
}
