package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Removal interface {
	RetireAtOnce(
		ctx context.Context,
		ns domain.Namespace,
		state domain.ArrowState,
		isUnneeded func(
			ctx context.Context,
		) (bool, error),
	) error
}
