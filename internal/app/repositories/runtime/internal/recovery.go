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
		endedLate func(
			ctx context.Context,
		),
		takenAway func(
			ctx context.Context,
			ns domain.Namespace,
		) error,
	)
	PutOff(
		ctx context.Context,
		ns domain.Namespace,
		err error,
		again func(
			ctx context.Context,
		),
	)
	Drop(
		ns domain.Namespace,
	)
	Resume(
		ctx context.Context,
	) (hasSettled bool, err error)
	Settle(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
