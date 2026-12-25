package store

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store/internal/catalogued"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Extensions interface {
	Versions(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
	ParentVersions(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
	HeldManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, bool)
}

func (r *storeService) Versions(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	return catalogued.Versions(ctx, r.db, ns)
}

func (r *storeService) ParentVersions(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Arrow, error) {
	versions, err := r.Versions(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("reader parent versions: %w", err)
	}
	if len(versions) > 0 {
		return versions, nil
	}
	held, _, isHeld := r.heldDefault(ctx, parent.BareNamespace())
	if !isHeld {
		return nil, nil
	}
	return []domain.Arrow{*held}, nil
}

func (r *storeService) HeldManifest(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, bool) {
	if r.vault == nil || r.manifold == nil {
		return nil, false
	}
	arrow, _, isHeld := r.readHeld(ctx, ns)
	return arrow, isHeld
}
