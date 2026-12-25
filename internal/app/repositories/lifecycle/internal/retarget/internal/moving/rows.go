package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rows interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	ListRows(
		ctx context.Context,
	) ([]domain.Namespace, error)
	ReleaseName(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
