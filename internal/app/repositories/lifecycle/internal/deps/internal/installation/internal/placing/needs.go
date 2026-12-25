package placing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Needs interface {
	Needs(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
