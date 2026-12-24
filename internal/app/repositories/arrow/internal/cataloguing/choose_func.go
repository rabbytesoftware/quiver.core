package cataloguing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ChooseFunc func(
	ctx context.Context,
	identity domain.Namespace,
	newest *domain.Arrow,
) (*domain.Arrow, error)
