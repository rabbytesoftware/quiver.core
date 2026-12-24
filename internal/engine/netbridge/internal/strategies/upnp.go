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
	discover func(ctx context.Context) ([]upnpIGD, error)
	localIPs func() ([]string, error)
	now      func() time.Time
	added    *grants
}

func NewUPnP() Strategy {
	return &upnpStrategy{
		discover: discoverIGDs,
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
) (time.Duration, error) {
	igd, err := s.gateway(ctx)
	if err != nil {
		return 0, err
	}
	ips, err := s.localIPs()
	if err != nil {
		return 0, err
	}
	number, err := portNumber(port)
	if err != nil {
		return 0, err
	}
	granted := upnpLease(lease)
	protocols := upnpProtocols(protocol)
	refused := make([]error, len(protocols))
	for i, proto := range protocols {
		refused[i] = s.add(ctx, igd, mapping{number: number, protocol: proto}, ips[0], granted)
	}
	err = explain(refused)
	if err != nil {
		return 0, err
	}
	return time.Duration(granted) * time.Second, nil
}

func (s *upnpStrategy) add(
	ctx context.Context,
	igd upnpIGD,
	wanted mapping,
	client string,
	seconds uint32,
) error {
	began := s.now().Round(0)
	err := igd.AddPortMappingCtx(
		ctx, "", wanted.number, wanted.protocol, wanted.number, client, true, mappingDescription, seconds,
	)
	if err != nil {
		return err
	}
	s.added.keep(wanted, grant{client: client, until: began.Add(time.Duration(seconds) * time.Second)})
	return nil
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
		err = errors.Join(err, s.takeBack(ctx, igd, mapping{number: number, protocol: proto}))
	}
	return err
}

func (s *upnpStrategy) takeBack(
	ctx context.Context,
	igd upnpIGD,
	open mapping,
) error {
	own, err := s.isOwn(ctx, igd, open)
	if err != nil {
		return fmt.Errorf("upnp: read who opened port %d: %w", open.number, err)
	}
	if !own {
		return nil
	}
	err = igd.DeletePortMappingCtx(ctx, "", open.number, open.protocol)
	if err != nil && faultCode(err) != noSuchEntry {
		return err
	}
	s.added.drop(open)
	return nil
}

func (s *upnpStrategy) isOwn(
	ctx context.Context,
	igd upnpIGD,
	open mapping,
) (bool, error) {
	_, client, _, description, _, err := igd.GetSpecificPortMappingEntryCtx(ctx, "", open.number, open.protocol)
	if faultCode(err) == noSuchEntry {
		return false, nil
	}
	ips, unknown := s.localIPs()
	if err != nil && s.added.runs(open, s.now().Round(0), ips) {
		return true, nil
	}
	err = errors.Join(err, unknown)
	if err != nil {
		return false, err
	}
	return slices.Contains(ips, client) && strings.Contains(strings.ToLower(description), mappingDescription), nil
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
