package placing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	Advance(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
		known *manifest.Fetched,
	) error
}
