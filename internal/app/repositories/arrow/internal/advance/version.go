package advance

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (a *advancer) FetchVersion(
	ctx context.Context,
	ns domain.Namespace,
) (manifest.Fetched, error) {
	identity, found, err := a.store.ResolveInstall(ctx, ns, arrowstore.FromFreshRefs())
	if err != nil {
		return manifest.Fetched{}, fmt.Errorf("fetch version %s: %w", ns, apperrors.FromResolve(err))
	}
	version, err := a.store.ResolveAdoption(ctx, identity, found.Resolved.Ref)
	if err != nil {
		return manifest.Fetched{}, fmt.Errorf("fetch version %s: %w", ns, apperrors.FromResolve(err))
	}
	arrow, err := a.manifold.ParseArrow(version.Manifest)
	if err != nil {
		return manifest.Fetched{}, fmt.Errorf("fetch version %s: %w: %w", ns, apperrors.ErrInvalidManifest, err)
	}
	arrow.Namespace = version.Identity
	arrow.SelectorKind = version.Kind
	arrow.Resolved = version.Resolved
	return manifest.Fetched{
		Arrow:    arrow,
		Raw:      version.Manifest,
		Filename: version.Filename,
		Release:  domain.Available{Ref: version.Resolved.Ref, Commit: version.Resolved.Commit},
	}, nil
}

func (a *advancer) RefetchVersion(
	ctx context.Context,
	ns domain.Namespace,
	release domain.Available,
) (manifest.Fetched, error) {
	return a.askTarget(ctx, ns, release)
}
