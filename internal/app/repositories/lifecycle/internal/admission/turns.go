package admission

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Turns interface {
	IsLeaving(
		parent domain.Namespace,
	) bool
	Join(
		extension domain.Namespace,
		parent domain.Namespace,
		link func() error,
	) error
	Return(
		extension domain.Namespace,
		parent domain.Namespace,
		link func() error,
	) error
}
