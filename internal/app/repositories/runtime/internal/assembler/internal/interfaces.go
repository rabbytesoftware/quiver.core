package assemblerinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type SocketProvider interface {
	Prepare(
		ns domain.Namespace,
	) (string, error)
}

type Ports interface {
	Reserve(
		ctx context.Context,
		owner string,
		requests []netbridge.PortRequest,
	) error
	Ports(
		ctx context.Context,
		owner string,
	) ([]netbridge.ReservedPort, error)
}
