package runtime

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type noPorts struct{}

func orNoPorts(
	ports Ports,
) Ports {
	if ports == nil {
		return noPorts{}
	}
	return ports
}

func (noPorts) Reserve(
	context.Context,
	string,
	[]netbridge.PortRequest,
) error {
	return nil
}

func (noPorts) Ports(
	context.Context,
	string,
) ([]netbridge.ReservedPort, error) {
	return nil, nil
}

func (noPorts) Expose(
	context.Context,
	string,
	[]string,
) error {
	return nil
}

func (noPorts) Release(
	context.Context,
	string,
) error {
	return nil
}

func (noPorts) Forwards() bool {
	return false
}

func (noPorts) StartRenewal(
	context.Context,
) {
}

func (noPorts) StopRenewal(
	context.Context,
) error {
	return nil
}
