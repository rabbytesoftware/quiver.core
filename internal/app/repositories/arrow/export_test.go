package arrow

import (
	"github.com/char2cs/asynx"

	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	arrowinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

// NewTestable exposes arrowService construction for unit tests. It registers no
// projections, so a test that only exercises one method is not made to drive
// the event loop.
func NewTestable(
	r arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	opts ...Option,
) Arrow {
	return newService(r, axArrow, v, m, resolveOptions(opts))
}

// NewTestableProjecting builds an arrowService with its subscribers registered,
// so tests can observe the order the single projection runs things in.
func NewTestableProjecting(
	r arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	hub apphub.WebSocketHub,
	opts ...Option,
) (Arrow, error) {
	s := newService(r, axArrow, v, m, resolveOptions(opts))

	hooks, err := arrowinternal.RegisterReactions(axArrow, r, v, hub)
	if err != nil {
		return nil, err
	}
	s.Hooks = hooks

	return s, nil
}
