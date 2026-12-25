package advance

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Versions interface {
	RefetchVersion(
		ctx context.Context,
		ns domain.Namespace,
		release domain.Available,
	) (manifest.Fetched, error)
	FetchVersion(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	RequireAccepted(
		ctx context.Context,
		ns domain.Namespace,
		version *domain.Arrow,
	) error
}
