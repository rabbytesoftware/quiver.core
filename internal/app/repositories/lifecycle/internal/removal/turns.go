package removal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Turns interface {
	TakeToUninstall(
		parent domain.Namespace,
		extensions []domain.Namespace,
	) (done func(), holder domain.Namespace, err error)
	AwaitToUninstall(
		ctx context.Context,
		parent domain.Namespace,
		extensions []domain.Namespace,
		prepare func(
			ctx context.Context,
		) error,
	) (done func(), err error)
}
