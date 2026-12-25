package version

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	FetchVersion(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	RefetchVersion(
		ctx context.Context,
		ns domain.Namespace,
		release domain.Available,
	) (manifest.Fetched, error)
}
