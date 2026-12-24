package store

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type AcceptFunc func(
	ctx context.Context,
	arrow *domain.Arrow,
) (bool, error)
