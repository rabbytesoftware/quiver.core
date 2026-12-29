package runtimeinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Recovery interface {
	RecoverTransients(
		ctx context.Context,
		listArrows func(
			ctx context.Context,
		) ([]models.ArrowView, error),
		listRuntimeAggregates func(
			ctx context.Context,
		) ([]domain.Namespace, error),
	)
}
