package removal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type TakeFn func(
	ctx context.Context,
	parent domain.Namespace,
) (done func(), err error)
