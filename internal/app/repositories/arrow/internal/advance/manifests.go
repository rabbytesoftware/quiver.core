package advance

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

type Manifests interface {
	ResolveNew(
		ctx context.Context,
		ns domain.Namespace,
		exists func(
			ctx context.Context,
			ns domain.Namespace,
		) (bool, error),
	) (identity domain.Namespace, arrow *domain.Arrow, err error)
	ResolveAdoption(
		ctx context.Context,
		ns domain.Namespace,
		resolvedRef string,
	) (manifest.Adoption, error)
	CachedAtCommit(
		ctx context.Context,
		identity domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, vault.ManifestFile, bool)
}
