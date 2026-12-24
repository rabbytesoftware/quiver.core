package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Manifests interface {
	HeldManifest(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, bool)
}
