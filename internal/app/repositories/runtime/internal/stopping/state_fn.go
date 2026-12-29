package stopping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type StateFn func(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error)
