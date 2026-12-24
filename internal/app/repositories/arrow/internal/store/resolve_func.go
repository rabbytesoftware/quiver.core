package store

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ResolveFunc func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error)
