package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Joining interface {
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
