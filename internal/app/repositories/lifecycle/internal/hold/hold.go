package hold

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const switching = "switching to another version"

type Hold interface {
	Entering
	Taking

	IsTaken(
		ns domain.Namespace,
	) bool
}

type hold struct {
	mu      sync.Mutex
	inside  map[domain.Namespace]int
	taken   map[domain.Namespace]possession
	changed chan struct{}
}

func New() Hold {
	return &hold{
		inside:  map[domain.Namespace]int{},
		taken:   map[domain.Namespace]possession{},
		changed: make(chan struct{}),
	}
}

func (h *hold) Enter(
	op string,
	names ...domain.Namespace,
) (leave func(), err error) {
	return h.enterUnless(op, names, possession.isTaken)
}

func (h *hold) Use(
	op string,
	ns domain.Namespace,
) (leave func(), err error) {
	return h.enterUnless(op, []domain.Namespace{ns}, possession.isClosed)
}

func (h *hold) enterUnless(
	op string,
	names []domain.Namespace,
	isShut func(
		p possession,
	) bool,
) (leave func(), err error) {
	names = keysOf(names)
	h.mu.Lock()
	defer h.mu.Unlock()
	if slices.ContainsFunc(names, func(ns domain.Namespace) bool { return isShut(h.taken[ns]) }) {
		return nil, apperrors.NewStateViolation(op, switching)
	}
	for _, ns := range names {
		h.inside[ns]++
	}
	return sync.OnceFunc(func() { h.leave(names) }), nil
}

func keysOf(
	names []domain.Namespace,
) []domain.Namespace {
	keys := make([]domain.Namespace, len(names))
	for at, ns := range names {
		keys[at] = domain.Namespace(strings.ToLower(ns.String()))
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

func (h *hold) leave(
	names []domain.Namespace,
) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ns := range names {
		h.inside[ns]--
		if h.inside[ns] > 0 {
			continue
		}
		delete(h.inside, ns)
	}
	close(h.changed)
	h.changed = make(chan struct{})
}

func (h *hold) Take(
	ctx context.Context,
	names ...domain.Namespace,
) (letGo func(), err error) {
	names = keysOf(names)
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

func (h *hold) Lend(
	ns domain.Namespace,
) {
	h.pass(ns, closed, lent)
}

func (h *hold) Reclaim(
	ctx context.Context,
	ns domain.Namespace,
) error {
	h.pass(ns, lent, closed)
	if h.emptied(ctx, keysOf([]domain.Namespace{ns})) {
		return nil
	}
	h.pass(ns, closed, lent)
	return fmt.Errorf("wait for the requests of %s: %w", ns, ctx.Err())
}

func (h *hold) pass(
	ns domain.Namespace,
	from possession,
	to possession,
) {
	key := keysOf([]domain.Namespace{ns})[0]
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.taken[key] == from {
		h.taken[key] = to
	}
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
	if slices.ContainsFunc(names, func(ns domain.Namespace) bool { return h.taken[ns].isTaken() }) {
		return false
	}
	for _, ns := range names {
		h.taken[ns] = closed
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
	key := keysOf([]domain.Namespace{ns})[0]
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.taken[key].isClosed()
}
