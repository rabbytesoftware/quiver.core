package placement

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type RecordAppFn func(
	ctx context.Context,
	ns domain.Namespace,
	placed *bool,
) error
