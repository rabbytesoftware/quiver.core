package cataloguing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Folders interface {
	OrderRemoval(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
