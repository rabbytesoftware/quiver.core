package store

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
		check func(
			ctx context.Context,
			arrow *domain.Arrow,
		) (bool, error),
	) (*domain.Arrow, error)
	NewerAccepted(
		ctx context.Context,
		current domain.Arrow,
		ahead domain.Available,
		check func(
			ctx context.Context,
			arrow *domain.Arrow,
		) (bool, error),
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
	check func(
		ctx context.Context,
		arrow *domain.Arrow,
	) (bool, error),
) (*domain.Arrow, error) {
	snap, err := r.manifold.Snapshot(ctx, identity)
	if err != nil {
		return nil, fmt.Errorf("releases of %s: %w", identity, wrapManifoldErr("snapshot", err))
	}
	return r.firstAccepted(ctx, identity, kind, manifold.Releases(kind, identity.Ref(), snap), check)
}

func (r *storeService) NewerAccepted(
	ctx context.Context,
	current domain.Arrow,
	ahead domain.Available,
	check func(
		ctx context.Context,
		arrow *domain.Arrow,
	) (bool, error),
) (*domain.Arrow, error) {
	snap, err := r.manifold.Snapshot(ctx, current.Namespace)
	if err != nil {
		return nil, fmt.Errorf("releases of %s: %w", current.Namespace, wrapManifoldErr("snapshot", err))
	}
	releases := manifold.Releases(current.SelectorKind, current.Namespace.Ref(), snap)
	if len(releases) == 0 {
		releases = []domain.Available{ahead}
	}
	return r.firstAccepted(ctx, current.Namespace, current.SelectorKind, newerThan(current.Resolved, releases), check)
}

func newerThan(
	installed domain.Resolved,
	releases []domain.Available,
) []domain.Available {
	at := slices.IndexFunc(releases, func(release domain.Available) bool { return release.Ref == installed.Ref })
	if at < 0 {
		return releases[:1]
	}
	if releases[at].Commit != installed.Commit {
		at++
	}
	return releases[:at]
}

func (r *storeService) firstAccepted(
	ctx context.Context,
	identity domain.Namespace,
	kind domain.SelectorKind,
	releases []domain.Available,
	check func(
		ctx context.Context,
		arrow *domain.Arrow,
	) (bool, error),
) (*domain.Arrow, error) {
	for _, release := range releases[:min(len(releases), releasesReadAtMost)] {
		arrow, err := r.acceptedAt(ctx, identity, release, check)
		if err != nil {
			return nil, fmt.Errorf("release %s of %s: %w", release.Ref, identity, err)
		}
		if arrow == nil {
			continue
		}
		arrow.SelectorKind, arrow.Resolved = kind, resolvedAt(release)
		return arrow, nil
	}
	return nil, nil
}

func (r *storeService) acceptedAt(
	ctx context.Context,
	identity domain.Namespace,
	release domain.Available,
	check func(
		ctx context.Context,
		arrow *domain.Arrow,
	) (bool, error),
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

func (r *storeService) CacheRelease(
	ctx context.Context,
	identity domain.Namespace,
	release domain.Available,
) error {
	absent := func(context.Context, domain.Namespace) (bool, error) { return false, nil }
	_, err := r.fetchAtCommit(ctx, identity, release, absent)
	return err
}
