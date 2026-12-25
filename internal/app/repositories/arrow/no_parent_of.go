package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func noParentOf(
	context.Context,
	domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	return "", false, nil
}
