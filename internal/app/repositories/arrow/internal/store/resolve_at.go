package store

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (r *storeService) ResolveAt(
	ctx context.Context,
	identity domain.Namespace,
	target domain.Available,
	exists ExistsFunc,
) (*domain.Arrow, error) {
	settled, kind, _, err := identify(ctx, identity, r.manifold.Snapshot)
	if err != nil {
		return nil, fmt.Errorf("resolve at %s: %w", target.Ref, err)
	}
	if settled != identity {
		return nil, fmt.Errorf("resolve at %s: %s names %s: %w", target.Ref, identity, settled, apperrors.ErrInvalidNamespace)
	}

	arrow, err := r.fetchAtCommit(ctx, identity, target, exists)
	if err != nil {
		return nil, fmt.Errorf("resolve at %s: %w", target.Ref, err)
	}
	arrow.Namespace = identity
	arrow.SelectorKind = kind
	arrow.Resolved = resolvedAt(target)
	return arrow, nil
}
