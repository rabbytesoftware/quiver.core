package advance

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type StrandedCheck func(
	ctx context.Context,
	parent domain.Namespace,
	brought *domain.Arrow,
) error
