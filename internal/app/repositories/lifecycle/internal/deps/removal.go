package deps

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
