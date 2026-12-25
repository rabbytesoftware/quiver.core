package cataloguing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Versions interface {
	Versions(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Arrow, error)
}
