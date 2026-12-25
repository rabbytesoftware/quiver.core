package arrowinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type KeepNamedFn func(
	ctx context.Context,
	arrow domain.Arrow,
) error
