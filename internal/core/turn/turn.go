package turn

import (
	"context"
	"sync"
)

type Turn[K comparable] interface {
	Take(
		ctx context.Context,
		key K,
	) (done func(), err error)
}

type turn[K comparable] struct {
	mu    sync.Mutex
	lines map[K]*line
}

func New[K comparable]() Turn[K] {
	return &turn[K]{lines: make(map[K]*line)}
}

func (t *turn[K]) Take(
	ctx context.Context,
	key K,
) (done func(), err error) {
	joined := t.join(key)
	select {
	case joined.first <- struct{}{}:
	case <-ctx.Done():
		t.leave(key)
		return nil, ctx.Err()
	}
	done = func() {
		<-joined.first
		t.leave(key)
	}
	if ctx.Err() != nil {
		done()
		return nil, ctx.Err()
	}
	return done, nil
}

func (t *turn[K]) join(
	key K,
) *line {
	t.mu.Lock()
	defer t.mu.Unlock()
	joined, exists := t.lines[key]
	if !exists {
		joined = &line{first: make(chan struct{}, 1)}
		t.lines[key] = joined
	}
	joined.length++
	return joined
}

func (t *turn[K]) leave(
	key K,
) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lines[key].length--
	if t.lines[key].length == 0 {
		delete(t.lines, key)
	}
}
