package kin

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dropping interface {
	Mark(
		ctx context.Context,
		lost []domain.Namespace,
		target *domain.Arrow,
	) (dropped []domain.Namespace, err error)
	Arm()
	HoldLook() (release func())
}
