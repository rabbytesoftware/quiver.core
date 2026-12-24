package leftover

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Deps interface {
	Needs(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
