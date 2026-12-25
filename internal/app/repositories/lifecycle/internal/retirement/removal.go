package retirement

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Removal interface {
	RetireUnneeded(
		ctx context.Context,
		ns domain.Namespace,
		isUnneeded func(
			ctx context.Context,
		) (bool, error),
		leave func(
			ctx context.Context,
		) error,
	) error
}
