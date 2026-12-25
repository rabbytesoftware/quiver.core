package retirement

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping interface {
	NeedsParent(
		ctx context.Context,
		parent domain.Namespace,
	) (bool, error)
}
