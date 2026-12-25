package discovery

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ParentsFn func(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Arrow, error)
