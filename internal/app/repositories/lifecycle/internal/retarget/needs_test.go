package retarget

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (w *world) Add(
	names []domain.Namespace,
) (drop func()) {
	w.needed = names
	return func() { w.needed = nil }
}

type takenNames struct {
	taken  []domain.Namespace
	err    error
	onTake func()
}

func (n *takenNames) Take(
	ctx context.Context,
	names ...domain.Namespace,
) (letGo func(), err error) {
	if n.err != nil {
		return nil, n.err
	}
	if n.onTake != nil {
		n.onTake()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	n.taken = append(n.taken, names...)
	return func() {
		n.taken = slices.DeleteFunc(n.taken, func(ns domain.Namespace) bool { return slices.Contains(names, ns) })
	}, nil
}

func (n *takenNames) IsTaken(
	ns domain.Namespace,
) bool {
	return slices.Contains(n.taken, ns)
}

func (n *takenNames) areFree() bool {
	return len(n.taken) == 0
}
