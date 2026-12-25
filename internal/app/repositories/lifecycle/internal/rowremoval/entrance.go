package rowremoval

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Entrance interface {
	EnterNames(
		op string,
		names ...domain.Namespace,
	) (leave func(), err error)
}
