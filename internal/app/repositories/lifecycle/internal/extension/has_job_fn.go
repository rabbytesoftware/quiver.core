package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type HasJobFn func(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error)
