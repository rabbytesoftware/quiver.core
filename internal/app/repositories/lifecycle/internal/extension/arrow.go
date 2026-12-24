package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Arrow interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ParentVersions(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
	MarkUserInstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
