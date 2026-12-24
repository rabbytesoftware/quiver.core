package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	moving.Arrow

	Exists(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	FetchVersion(
		ctx context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error)
	RefetchVersion(
		ctx context.Context,
		ns domain.Namespace,
		release domain.Available,
	) (manifest.Fetched, error)
	RecordUsage(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
