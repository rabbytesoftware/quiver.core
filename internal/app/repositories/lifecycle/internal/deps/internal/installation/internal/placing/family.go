package placing

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Family interface {
	Choose(
		ctx context.Context,
		ns domain.Namespace,
	) (release domain.Arrow, parent domain.Namespace, err error)
	Join(
		ctx context.Context,
		ns domain.Namespace,
		parent domain.Namespace,
	) (undo func(
		ctx context.Context,
	) error, err error)
	Leave(
		ctx context.Context,
		ns domain.Namespace,
	) error
}
