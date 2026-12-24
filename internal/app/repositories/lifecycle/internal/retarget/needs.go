package retarget

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Needs interface {
	Add(
		names []domain.Namespace,
	) (drop func())
}
