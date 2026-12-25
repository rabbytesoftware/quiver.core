package order

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Manifests interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ResolveManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
}
