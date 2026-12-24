package joining

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type WaitsFn func(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error)
