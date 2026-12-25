//go:build integration

package downloads_test

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

var errNoAnswer = errors.New("the host does not answer")

type quietHost struct {
	manifold.Manifold
	quiet atomic.Bool
}

func (q *quietHost) wrap(
	inner manifold.Manifold,
) manifold.Manifold {
	q.Manifold = inner
	return q
}

func (q *quietHost) FreshSnapshot(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RefSnapshot, error) {
	if q.quiet.Load() {
		return domain.RefSnapshot{}, errNoAnswer
	}
	return q.Manifold.FreshSnapshot(ctx, ns)
}

func (q *quietHost) ResolveArrowAtCommit(
	ctx context.Context,
	ns domain.Namespace,
	ref string,
	commit string,
) (*domain.Arrow, []byte, string, error) {
	if q.quiet.Load() {
		return nil, nil, "", errNoAnswer
	}
	return q.Manifold.ResolveArrowAtCommit(ctx, ns, ref, commit)
}
