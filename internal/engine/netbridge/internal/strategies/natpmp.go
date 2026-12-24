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

const (
	natpmpTimeout  = 3 * time.Second
	maxNATPMPLease = 24 * time.Hour
)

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

func NewNATPMP() Strategy {
	return &natpmpStrategy{
		gateway:   gateway.DiscoverGateway,
		newClient: natpmpNewClient,
	}
}

func natpmpNewClient(
	gw net.IP,
) natpmpClient {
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
) (time.Duration, error) {
	gw, err := s.gateway()
	if err != nil {
		return 0, err
	}
	client := s.newClient(gw)
	granted := maxNATPMPLease
	opened := false
	for _, proto := range natpmpProtocols(protocol) {
		mapped, refused := mapPort(ctx, client, proto, port, lease)
		err = errors.Join(err, refused)
		opened = opened || refused == nil
		granted = min(granted, mapped)
	}
	if err != nil && opened {
		return 0, fmt.Errorf("%w: %w", ErrInDoubt, err)
	}
	return granted, err
}

func mapPort(
	ctx context.Context,
	client natpmpClient,
	proto string,
	port int,
	lease time.Duration,
) (time.Duration, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	mapped, err := client.AddPortMapping(proto, port, port, int(max(lease, time.Second)/time.Second))
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInDoubt, err)
	}
	if int(mapped.MappedExternalPort) != port {
		return 0, errors.Join(
			fmt.Errorf("%w: asked for %d, got %d", ErrOtherPort, port, mapped.MappedExternalPort),
			giveBack(client, proto, port),
		)
	}
	if mapped.PortMappingLifetimeInSeconds == 0 {
		return 0, ErrNoTime
	}
	return time.Duration(mapped.PortMappingLifetimeInSeconds) * time.Second, nil
}

func giveBack(
	client natpmpClient,
	proto string,
	port int,
) error {
	_, err := client.AddPortMapping(proto, port, 0, 0)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInDoubt, err)
	}
	return nil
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

func natpmpProtocols(
	p netbridge.Protocol,
) []string {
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
