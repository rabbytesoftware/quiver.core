package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type planJob func(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (target domain.Available, needed bool, err error)
