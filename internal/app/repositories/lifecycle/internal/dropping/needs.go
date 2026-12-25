package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Needs interface {
	HasDependents(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)
}
