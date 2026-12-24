package retarget

import (
	"context"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type takenNames struct {
	taken []domain.Namespace
	err   error
}

func (n *takenNames) Take(
	_ context.Context,
	names ...domain.Namespace,
) (letGo func(), err error) {
	if n.err != nil {
		return nil, n.err
	}
	n.taken = names
	return func() { n.taken = nil }, nil
}

func (n *takenNames) IsTaken(
	ns domain.Namespace,
) bool {
	return slices.Contains(n.taken, ns)
}

func (n *takenNames) areFree() bool {
	return len(n.taken) == 0
}
