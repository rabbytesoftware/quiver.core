package hold

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const switching = "switching to another version"

type Hold interface {
	Enter(
		op string,
		ns domain.Namespace,
	) (leave func(), err error)
	Take(
		ctx context.Context,
		names ...domain.Namespace,
	) (letGo func(), err error)
	IsTaken(
		ns domain.Namespace,
	) bool
}

type hold struct {
	mu      sync.Mutex
	inside  map[domain.Namespace]int
	taken   map[domain.Namespace]bool
	changed chan struct{}
}

func New() Hold {
	return &hold{
		inside:  map[domain.Namespace]int{},
		taken:   map[domain.Namespace]bool{},
		changed: make(chan struct{}),
	}
}

func (h *hold) Enter(
	op string,
	ns domain.Namespace,
) (leave func(), err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.taken[ns] {
		return nil, apperrors.NewStateViolation(op, switching)
	}
	h.inside[ns]++
	return sync.OnceFunc(func() { h.leave(ns) }), nil
}

func (h *hold) leave(
	ns domain.Namespace,
) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.inside[ns]--
	maps.DeleteFunc(h.inside, func(_ domain.Namespace, count int) bool { return count == 0 })
	h.announce()
}

func (h *hold) announce() {
	close(h.changed)
	h.changed = make(chan struct{})
}

func (h *hold) Take(
	ctx context.Context,
	names ...domain.Namespace,
) (letGo func(), err error) {
	if !h.reserve(names) {
		return nil, apperrors.NewStateViolation("switch", switching)
	}
	letGo = sync.OnceFunc(func() { h.free(names) })
	if !h.emptied(ctx, names) {
		letGo()
		return nil, fmt.Errorf("wait for the requests of %s: %w", names, ctx.Err())
	}
	return letGo, nil
}

func (h *hold) emptied(
	ctx context.Context,
	names []domain.Namespace,
) bool {
	isEmpty, changed := h.look(names)
	for !isEmpty && waited(ctx, changed) {
		isEmpty, changed = h.look(names)
	}
	return isEmpty
}

func waited(
	ctx context.Context,
	changed <-chan struct{},
) bool {
	select {
	case <-changed:
		return true
	case <-ctx.Done():
		return false
	}
}

func (h *hold) reserve(
	names []domain.Namespace,
) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if slices.ContainsFunc(names, func(ns domain.Namespace) bool { return h.taken[ns] }) {
		return false
	}
	for _, ns := range names {
		h.taken[ns] = true
	}
	return true
}

func (h *hold) look(
	names []domain.Namespace,
) (isEmpty bool, changed <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hasRequest := func(ns domain.Namespace) bool { return h.inside[ns] > 0 }
	return !slices.ContainsFunc(names, hasRequest), h.changed
}

func (h *hold) free(
	names []domain.Namespace,
) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ns := range names {
		delete(h.taken, ns)
	}
}

func (h *hold) IsTaken(
	ns domain.Namespace,
) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.taken[ns]
}
