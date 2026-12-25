package arrow

import (
	"github.com/char2cs/asynx"

	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	arrowinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func NewTestable(
	r arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	opts ...Option,
) Arrow {
	return newService(r, axArrow, orEmpty(v), m, resolveOptions(opts))
}

func NewTestableProjecting(
	r arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	hub apphub.WebSocketHub,
	opts ...Option,
) (Arrow, error) {
	s := newService(r, axArrow, orEmpty(v), m, resolveOptions(opts))

	hooks, err := arrowinternal.RegisterReactions(axArrow, r, v, hub, s.KeepNamed)
	if err != nil {
		return nil, err
	}
	s.Hooks = hooks

	return s, nil
}

func orEmpty(
	v vault.Vault,
) vault.Vault {
	if v == nil {
		return &mocks.Vault{}
	}
	return v
}
