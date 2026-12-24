package acceptance

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ParentOfFn func(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error)
