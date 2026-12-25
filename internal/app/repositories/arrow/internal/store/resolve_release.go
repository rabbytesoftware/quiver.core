package store

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (r *storeService) ResolveRelease(
	ctx context.Context,
	identity domain.Namespace,
	release models.Release,
) (*domain.Arrow, error) {
	if release.Filename == "" {
		return nil, fmt.Errorf("resolve release: manifest has no filename: %w", apperrors.ErrInvalidManifest)
	}
	arrow, err := r.manifold.ParseArrow(release.Manifest)
	if err != nil {
		return nil, fmt.Errorf("resolve release: %w: %w", apperrors.ErrInvalidManifest, err)
	}
	if err := r.cacheRelease(ctx, identity, arrow, release); err != nil {
		return nil, fmt.Errorf("resolve release: %w", err)
	}
	arrow.Namespace = identity
	arrow.SelectorKind = release.SelectorKind
	arrow.Resolved = resolvedAt(release.Target)
	return arrow, nil
}

func (r *storeService) cacheRelease(
	ctx context.Context,
	identity domain.Namespace,
	arrow *domain.Arrow,
	release models.Release,
) error {
	if err := r.vault.DeleteArrow(ctx, identity); err != nil {
		return fmt.Errorf("purge cached manifest: %w", err)
	}
	file := manifest.Cacheable(arrow, release.Manifest, release.Filename)
	file.Ref = release.Target.Ref
	file.Commit = release.Target.Commit
	if err := r.vault.PutArrow(ctx, identity, file); err != nil {
		return fmt.Errorf("cache manifest: %w", err)
	}
	return nil
}
