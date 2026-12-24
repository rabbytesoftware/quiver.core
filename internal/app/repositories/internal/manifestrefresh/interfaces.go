package manifestrefresh

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Catalog interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	RefreshToTarget(
		ctx context.Context,
		ns domain.Namespace,
		target domain.Available,
	) (*domain.Arrow, error)
}
