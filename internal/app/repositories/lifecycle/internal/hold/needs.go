package hold

import (
	"maps"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Needs interface {
	Add(
		names []domain.Namespace,
	) (drop func())
	Cover(
		row domain.Namespace,
	) bool
}

type needs struct {
	mu    sync.Mutex
	next  int
	names map[int][]domain.Namespace
}

func NewNeeds() Needs {
	return &needs{names: map[int][]domain.Namespace{}}
}

func (n *needs) Add(
	names []domain.Namespace,
) (drop func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.next++
	id := n.next
	n.names[id] = names
	return func() { n.drop(id) }
}

func (n *needs) drop(
	id int,
) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.names, id)
}

func (n *needs) Cover(
	row domain.Namespace,
) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	all := slices.Concat(slices.Collect(maps.Values(n.names))...)
	return slices.ContainsFunc(all, func(name domain.Namespace) bool { return row.IsSelectedBy(name.String()) })
}
