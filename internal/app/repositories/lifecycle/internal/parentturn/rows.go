package parentturn

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rows interface {
	Get(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
}
