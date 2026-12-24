package store

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset"
)

const releasesReadAtMost = 10

type Releases interface {
	NewestAccepted(
		ctx context.Context,
		identity domain.Namespace,
		kind domain.SelectorKind,
		check AcceptFunc,
	) (*domain.Arrow, error)
	CacheRelease(
		ctx context.Context,
		identity domain.Namespace,
		release domain.Available,
	) error
}

func (r *storeService) NewestAccepted(
	ctx context.Context,
	identity domain.Namespace,
	kind domain.SelectorKind,
	check AcceptFunc,
) (*domain.Arrow, error) {
	snap, err := r.manifold.Snapshot(ctx, identity)
	if err != nil {
		return nil, fmt.Errorf("releases of %s: %w", identity, wrapManifoldErr("snapshot", err))
	}
	releases := manifold.Releases(kind, identity.Ref(), snap)
	for _, release := range releases[:min(len(releases), releasesReadAtMost)] {
		arrow, err := r.acceptedAt(ctx, identity, release, check)
		if err != nil {
			return nil, fmt.Errorf("release %s of %s: %w", release.Ref, identity, err)
		}
		if arrow == nil {
			continue
		}
		arrow.SelectorKind, arrow.Resolved = kind, resolvedAt(release)
		arrow.Available = newerThan(release, releases[0])
		return arrow, nil
	}
	return nil, nil
}

func (r *storeService) acceptedAt(
	ctx context.Context,
	identity domain.Namespace,
	release domain.Available,
	check AcceptFunc,
) (*domain.Arrow, error) {
	arrow, _, _, err := r.manifestAt(ctx, identity, release)
	if isUnusable(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	accepted, err := check(ctx, arrow)
	if err != nil || !accepted {
		return nil, err
	}
	return arrow, nil
}

func isUnusable(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrNotFound) ||
		errors.Is(err, apperrors.ErrInvalidManifest) ||
		errors.Is(err, ruleset.ErrInvalidManifest) ||
		errors.Is(err, ruleset.ErrNoSupportedPlatform)
}

func newerThan(
	release domain.Available,
	newest domain.Available,
) *domain.Available {
	if release == newest {
		return nil
	}
	return &newest
}

func (r *storeService) CacheRelease(
	ctx context.Context,
	identity domain.Namespace,
	release domain.Available,
) error {
	absent := func(context.Context, domain.Namespace) (bool, error) { return false, nil }
	_, err := r.fetchAtCommit(ctx, identity, release, absent)
	return err
}
