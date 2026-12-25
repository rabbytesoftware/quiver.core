package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rows interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	AddDependency(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error)
	MarkUserInstalled(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
