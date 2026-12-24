package strategies

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/jackpal/gateway"
	natpmp "github.com/jackpal/go-nat-pmp"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

var ErrOtherPort = errors.New("nat-pmp: the router opened another port")

// natpmpClient defines the interface for NAT-PMP client operations.
type natpmpClient interface {
	GetExternalAddress() (*natpmp.GetExternalAddressResult, error)
	AddPortMapping(
		protocol string,
		internalPort int,
		externalPort int,
		lifetime int,
	) (*natpmp.AddPortMappingResult, error)
}

type natpmpStrategy struct {
	gateway   func() (net.IP, error)
	newClient func(net.IP) natpmpClient
}

// NewNATPMP returns a NAT-PMP port-forwarding strategy.
func NewNATPMP() Strategy {
	return &natpmpStrategy{
		gateway:   gateway.DiscoverGateway,
		newClient: natpmpNewClient,
	}
}

// natpmpTimeout bounds every exchange with the gateway. go-nat-pmp's default
// retries for about two minutes, which a gateway that does not speak NAT-PMP
// (most of them) turns into a two-minute stall of whoever asked.
const natpmpTimeout = 3 * time.Second

func natpmpNewClient(gw net.IP) natpmpClient {
	return natpmp.NewClientWithTimeout(gw, natpmpTimeout)
}

func (s *natpmpStrategy) Name() string {
	return "NAT-PMP"
}

func (s *natpmpStrategy) Available(
	ctx context.Context,
) bool {
	gw, err := s.gateway()
	if err != nil {
		return false
	}

	client := s.newClient(gw)
	_, err = client.GetExternalAddress()
	return err == nil
}

func (s *natpmpStrategy) Forward(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
	lease time.Duration,
) error {
	gw, err := s.gateway()
	if err != nil {
		return err
	}
	client := s.newClient(gw)
	for _, proto := range natpmpProtocols(protocol) {
		err = errors.Join(err, mapPort(ctx, client, proto, port, lease))
	}
	return err
}

func mapPort(
	ctx context.Context,
	client natpmpClient,
	proto string,
	port int,
	lease time.Duration,
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	mapped, err := client.AddPortMapping(proto, port, port, int(max(lease, time.Second)/time.Second))
	if err != nil {
		return err
	}
	if int(mapped.MappedExternalPort) == port {
		return nil
	}
	_, err = client.AddPortMapping(proto, port, 0, 0)
	return errors.Join(fmt.Errorf("%w: asked for %d, got %d", ErrOtherPort, port, mapped.MappedExternalPort), err)
}

func (s *natpmpStrategy) Reverse(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	gw, err := s.gateway()
	if err != nil {
		return err
	}
	client := s.newClient(gw)
	for _, proto := range natpmpProtocols(protocol) {
		err = errors.Join(err, unmapPort(ctx, client, proto, port))
	}
	return err
}

func unmapPort(
	ctx context.Context,
	client natpmpClient,
	proto string,
	port int,
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, err := client.AddPortMapping(proto, port, 0, 0)
	return err
}

func natpmpProtocols(p netbridge.Protocol) []string {
	switch p {
	case netbridge.ProtocolTCP:
		return []string{"tcp"}
	case netbridge.ProtocolUDP:
		return []string{"udp"}
	case netbridge.ProtocolTCPUDP:
		return []string{"tcp", "udp"}
	default:
		return []string{}
	}
}
