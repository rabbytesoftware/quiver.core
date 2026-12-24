package extensionrows

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Manifests interface {
	ParentVersions(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
	HeldManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, bool)
}
