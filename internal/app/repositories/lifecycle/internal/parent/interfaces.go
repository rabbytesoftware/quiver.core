package parent

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ListRepository(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
}

type Graph interface {
	PlaceExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error
	ReleaseExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error
}
