package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Turns interface {
	IsLeaving(
		parent domain.Namespace,
	) bool
	Join(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
		link func() error,
	) error
	Return(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
		link func() error,
	) error
}
