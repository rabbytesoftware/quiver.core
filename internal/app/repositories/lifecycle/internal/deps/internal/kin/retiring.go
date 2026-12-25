package kin

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Retiring interface {
	IsWanted(
		ctx context.Context,
		arrow domain.Arrow,
	) (bool, error)
	Retire(
		ctx context.Context,
		ns domain.Namespace,
		state domain.ArrowState,
		isUnneeded func(
			ctx context.Context,
		) (bool, error),
	) error
	RetireOnceFree(
		ctx context.Context,
		ns domain.Namespace,
		isUnneeded func(
			ctx context.Context,
		) (bool, error),
	) error
}
