package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Rest interface {
	IsAtRest(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	AwaitRest(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
