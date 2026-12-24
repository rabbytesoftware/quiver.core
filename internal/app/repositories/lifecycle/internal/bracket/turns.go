package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Turns interface {
	Take(
		ctx context.Context,
		parent domain.Namespace,
	) (done func(), err error)
}
