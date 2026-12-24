package assemblerinternal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type Ports interface {
	Reserve(
		ctx context.Context,
		owner string,
		requests []netbridge.PortRequest,
	) error
	CheckNumbers(
		ctx context.Context,
		owner string,
		requests []netbridge.PortRequest,
	) error
	Ports(
		ctx context.Context,
		owner string,
	) ([]netbridge.ReservedPort, error)
}
