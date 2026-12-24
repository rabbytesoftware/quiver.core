package removal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Stopper interface {
	BeginStop(
		ctx context.Context,
		ns domain.Namespace,
	) error
	AwaitStopped(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
