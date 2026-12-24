package strategies

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

const (
	maxUPnPLease       = 7 * 24 * time.Hour
	mappingDescription = "quiver"
)

type upnpStrategy struct {
	gateways *gateways
	localIPs func() ([]string, error)
	now      func() time.Time
	added    *grants
}

func NewUPnP() Strategy {
	return &upnpStrategy{
		gateways: newGateways(discoverIGDs, getLocalIPs),
		localIPs: getLocalIPs,
		now:      time.Now,
		added:    newGrants(),
	}
}

func (s *upnpStrategy) Name() string {
	return "UPnP"
}

func (s *upnpStrategy) Available(
	ctx context.Context,
) bool {
	return s.gateways.again(ctx) == nil
}

func (s *upnpStrategy) Forward(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
	lease time.Duration,
) (time.Duration, error) {
	wanted, err := mappingsOf(port, protocol)
	if err != nil {
		return 0, err
	}
	gateway, err := s.gatewayFor(ctx, wanted)
	if err != nil {
		return 0, err
	}
	granted := upnpLease(lease)
	refused := make([]error, len(wanted))
	for i, each := range wanted {
		refused[i] = s.add(ctx, gateway, each, granted)
	}
	err = explain(refused)
	if err != nil {
		return 0, err
	}
	return time.Duration(granted) * time.Second, nil
}

func (s *upnpStrategy) gatewayFor(
	ctx context.Context,
	asked []mapping,
) (internetGateway, error) {
	return s.gateways.known(ctx, s.added.madeAt(asked, s.now().Round(0)))
}

func (s *upnpStrategy) add(
	ctx context.Context,
	gateway internetGateway,
	wanted mapping,
	seconds uint32,
) error {
	began := s.now().Round(0)
	err := gateway.AddPortMappingCtx(
		ctx, "", wanted.number, wanted.protocol, wanted.number, gateway.network.client, true, mappingDescription, seconds,
	)
	if isFault(err) {
		s.gateways.letGo(gateway)
	}
	if err != nil {
		s.doubtIfSilent(gateway, err)
		return err
	}
	s.added.keep(wanted, grant{network: gateway.network, until: began.Add(time.Duration(seconds) * time.Second)})
	return nil
}

func (s *upnpStrategy) doubtIfSilent(
	gateway internetGateway,
	err error,
) {
	if err == nil || isFault(err) {
		return
	}
	s.gateways.doubt(gateway)
}

func (s *upnpStrategy) Reverse(
	ctx context.Context,
	port int,
	protocol netbridge.Protocol,
) error {
	open, err := mappingsOf(port, protocol)
	if err != nil {
		return err
	}
	gateway, err := s.gatewayFor(ctx, open)
	if err != nil {
		return err
	}
	for _, each := range open {
		err = errors.Join(err, s.takeBack(ctx, gateway, each))
	}
	return err
}

func (s *upnpStrategy) takeBack(
	ctx context.Context,
	gateway internetGateway,
	open mapping,
) error {
	own, err := s.isOwn(ctx, gateway, open)
	if err != nil {
		return fmt.Errorf("upnp: read who opened port %d: %w", open.number, err)
	}
	if !own {
		return nil
	}
	err = gateway.DeletePortMappingCtx(ctx, "", open.number, open.protocol)
	s.doubtIfSilent(gateway, err)
	if err != nil && faultCode(err) != noSuchEntry {
		return err
	}
	s.added.drop(open)
	return nil
}

func (s *upnpStrategy) isOwn(
	ctx context.Context,
	gateway internetGateway,
	open mapping,
) (bool, error) {
	_, client, _, description, _, err := gateway.GetSpecificPortMappingEntryCtx(ctx, "", open.number, open.protocol)
	s.doubtIfSilent(gateway, err)
	if faultCode(err) == noSuchEntry {
		return false, nil
	}
	ips, ipsErr := s.localIPs()
	if err != nil && s.added.runs(open, s.now().Round(0), gateway.network) {
		return true, nil
	}
	err = errors.Join(err, ipsErr)
	if err != nil {
		return false, err
	}
	return slices.Contains(ips, client) && strings.Contains(strings.ToLower(description), mappingDescription), nil
}

func mappingsOf(
	port int,
	protocol netbridge.Protocol,
) ([]mapping, error) {
	number, err := portNumber(port)
	if err != nil {
		return nil, err
	}
	protocols := upnpProtocols(protocol)
	mappings := make([]mapping, len(protocols))
	for i, name := range protocols {
		mappings[i] = mapping{number: number, protocol: name}
	}
	return mappings, nil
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

func upnpProtocols(
	p netbridge.Protocol,
) []string {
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

func discoverIGDs(
	ctx context.Context,
) ([]internetGateway, error) {
	clients, errs, err := internetgateway2.NewWANIPConnection1ClientsCtx(ctx)
	if err != nil {
		return nil, err
	}

	if len(errs) > 0 && len(clients) == 0 {
		return nil, errs[0]
	}

	result := make([]internetGateway, len(clients))
	for i, c := range clients {
		result[i] = internetGateway{
			upnpIGD: c,
			network: network{client: c.LocalAddr().String(), gateway: c.Location.Hostname()},
		}
	}

	return result, nil
}

func getLocalIPs() ([]string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var ips []string
	for _, addr := range addrs {
		ipnet, ok := addr.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() || ipnet.IP.To4() == nil {
			continue
		}
		ips = append(ips, ipnet.IP.String())
	}
	if len(ips) == 0 {
		return nil, errors.New("no non-loopback IPv4 address found")
	}
	return ips, nil
}
