package advance

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (a *advancer) InstalledManifest(
	ctx context.Context,
	ns domain.Namespace,
) (manifest.Fetched, error) {
	row, err := a.axArrow.Get(ctx, ns.String())
	if err != nil {
		return manifest.Fetched{}, fmt.Errorf("installed manifest %s: %w", ns, apperrors.FromRead(err))
	}
	release := domain.Available{Ref: row.Resolved.Ref, Commit: row.Resolved.Commit}
	_, file, _ := a.manifests.CachedAtCommit(ctx, ns, release)
	installed := manifestOf(&row)
	installed.Namespace = ns
	return manifest.Fetched{Arrow: &installed, Raw: file.Content, Filename: file.Filename, Release: release}, nil
}
