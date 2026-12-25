package bracket

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Settler interface {
	Settling(
		ns domain.Namespace,
	) bool
	RestoreAbandoned(
		ctx context.Context,
		ns domain.Namespace,
	)
}
