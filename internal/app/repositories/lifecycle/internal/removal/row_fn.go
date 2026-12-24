package removal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type RowFn func(
	ctx context.Context,
	ns domain.Namespace,
) error
