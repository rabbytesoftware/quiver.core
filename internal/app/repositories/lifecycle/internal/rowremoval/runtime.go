package rowremoval

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Runtime interface {
	Ended

	GetState(
		ctx context.Context,
		ns domain.Namespace,
	) (domain.ArrowState, error)
}
