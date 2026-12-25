package entrance

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type Names interface {
	Enter(
		op string,
		names ...domain.Namespace,
	) (leave func(), err error)
	Need(
		op string,
		names ...domain.Namespace,
	) (leave func(), err error)
	Use(
		op string,
		ns domain.Namespace,
	) (leave func(), err error)
}
