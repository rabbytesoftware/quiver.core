package strategies

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

var ErrNoIGD = errors.New("upnp: no internet gateway device found")

const maxUPnPLease = 7 * 24 * time.Hour

type upnpIGD interface {
	AddPortMappingCtx(
		ctx context.Context,
		remoteHost string,
		externalPort uint16,
		protocol string,
		internalPort uint16,
		internalClient string,
		enabled bool,
		description string,
		leaseDuration uint32,
	) error
	DeletePortMappingCtx(
		ctx context.Context,
		remoteHost string,
		externalPort uint16,
		protocol string,
	) error
}

type upnpStrategy struct {
	discover func(ctx context.Context) ([]upnpIGD, error)
	localIP  func() (string, error)
}

// NewUPnP returns a UPnP port-forwarding strategy.
func NewUPnP() Strategy {
	return &upnpStrategy{
		discover: discoverIGDs,
		localIP:  getLocalIP,
	}
}

func (s *upnpStrategy) Name() string {
	return "UPnP"
}

func (s *upnpStrategy) Available(
	ctx context.Context,
) bool {
	igds, err := s.discover(ctx)
	if err != nil {
		return false
	}

	return len(igds) > 0
}

func (s *upnpStrategy) Forward(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
	lease time.Duration,
) error {
	igd, err := s.gateway(ctx)
	if err != nil {
		return err
	}
	ip, err := s.localIP()
	if err != nil {
		return err
	}
	number, err := portNumber(port)
	if err != nil {
		return err
	}
	for _, proto := range upnpProtocols(protocol) {
		err = errors.Join(err, igd.AddPortMappingCtx(ctx, "", number, proto, number, ip, true, "quiver", upnpLease(lease)))
	}
	return err
}

func (s *upnpStrategy) Reverse(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	igd, err := s.gateway(ctx)
	if err != nil {
		return err
	}
	number, err := portNumber(port)
	if err != nil {
		return err
	}
	for _, proto := range upnpProtocols(protocol) {
		err = errors.Join(err, igd.DeletePortMappingCtx(ctx, "", number, proto))
	}
	return err
}

func (s *upnpStrategy) gateway(
	ctx context.Context,
) (upnpIGD, error) {
	igds, err := s.discover(ctx)
	if err != nil {
		return nil, err
	}
	if len(igds) == 0 {
		return nil, ErrNoIGD
	}
	return igds[0], nil
}

func portNumber(
	port int,
) (uint16, error) {
	if port < 1 || port > math.MaxUint16 {
		return 0, fmt.Errorf("port out of valid range: %d", port)
	}
	return uint16(port), nil
}

func upnpLease(
	lease time.Duration,
) uint32 {
	return uint32(min(max(lease, time.Second), maxUPnPLease).Seconds())
}

func upnpProtocols(p netbridge.Protocol) []string {
	switch p {
	case netbridge.ProtocolTCP:
		return []string{"TCP"}
	case netbridge.ProtocolUDP:
		return []string{"UDP"}
	case netbridge.ProtocolTCPUDP:
		return []string{"TCP", "UDP"}
	default:
		return []string{}
	}
}

func discoverIGDs(ctx context.Context) ([]upnpIGD, error) {
	clients, errs, err := internetgateway2.NewWANIPConnection1ClientsCtx(ctx)
	if err != nil {
		return nil, err
	}

	if len(errs) > 0 && len(clients) == 0 {
		return nil, errs[0]
	}

	result := make([]upnpIGD, len(clients))
	for i, c := range clients {
		result[i] = c
	}

	return result, nil
}

func getLocalIP() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}

	for _, addr := range addrs {
		ipnet, ok := addr.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() {
			continue
		}

		if ipv4 := ipnet.IP.To4(); ipv4 != nil {
			return ipv4.String(), nil
		}
	}

	return "", errors.New("no non-loopback IPv4 address found")
}
