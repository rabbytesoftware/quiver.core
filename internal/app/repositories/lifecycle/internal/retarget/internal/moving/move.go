package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type move func(
	ctx context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error
