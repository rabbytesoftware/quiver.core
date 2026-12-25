//go:build integration

package selfupdate_test

import (
	"context"
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

type heldHost struct {
	manifold.Manifold
	isHeld  atomic.Bool
	asked   chan struct{}
	answers chan struct{}
}

func newHeldHost() *heldHost {
	return &heldHost{asked: make(chan struct{}, 8), answers: make(chan struct{})}
}

func (h *heldHost) wrap(
	inner manifold.Manifold,
) manifold.Manifold {
	h.Manifold = inner
	return h
}

func (h *heldHost) FreshSnapshot(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RefSnapshot, error) {
	if !h.isHeld.Load() {
		return h.Manifold.FreshSnapshot(ctx, ns)
	}
	h.asked <- struct{}{}
	select {
	case <-ctx.Done():
		return domain.RefSnapshot{}, ctx.Err()
	case <-h.answers:
		return h.Manifold.FreshSnapshot(ctx, ns)
	}
}
