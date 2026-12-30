package discovery_test

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type resolveFunc = func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, []byte, string, error)
