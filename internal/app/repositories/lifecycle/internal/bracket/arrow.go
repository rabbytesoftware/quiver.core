package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	ResolveCatalogued(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	CheckAvailable(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Available, error)
	RefreshToTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
	Advance(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) error
}
