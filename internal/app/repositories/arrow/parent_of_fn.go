package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ParentOfFn func(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, linked bool, err error)

func noParentOf(
	context.Context,
	domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	return "", false, nil
}
