package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rows interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ParentVersions(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Arrow, error)
	NewestAccepted(
		ctx context.Context,
		ns domain.Namespace,
		accepts func(extension domain.Arrow) bool,
	) (*domain.Arrow, error)
}
