package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Turns interface {
	TakeFamily(
		ctx context.Context,
		member domain.Namespace,
	) (done func(), err error)
}
