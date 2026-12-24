package assemblerinternal

import "github.com/rabbytesoftware/quiver.core/internal/domain"

type SocketProvider interface {
	Prepare(
		ns domain.Namespace,
	) (string, error)
}
