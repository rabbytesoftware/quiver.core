package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
}
