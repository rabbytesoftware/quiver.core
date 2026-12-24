package kin

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Removal interface {
	RemoveWithParent(
		ctx context.Context,
		parent domain.Namespace,
		mayGo func(
			ctx context.Context,
		) error,
		leave func(
			ctx context.Context,
		) error,
	) error
	RetireUnneeded(
		ctx context.Context,
		ns domain.Namespace,
		isUnneeded func(
			ctx context.Context,
		) (bool, error),
		leave func(
			ctx context.Context,
		) error,
	) error
}
