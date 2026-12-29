package strategies

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

const ownIP = "192.168.1.100"

type upnpAsked struct {
	action      string
	port        uint16
	protocol    string
	client      string
	description string
	lease       uint32
}

type upnpEntry struct {
	client      string
	description string
	err         error
}

type mockUPnPIGD struct {
	addErrs   []error
	entry     upnpEntry
	deleteErr error
	asked     []upnpAsked
}

func (m *mockUPnPIGD) AddPortMappingCtx(
	_ context.Context,
	_ string,
	externalPort uint16,
	protocol string,
	_ uint16,
	internalClient string,
	_ bool,
	description string,
	leaseDuration uint32,
) error {
	m.asked = append(m.asked, upnpAsked{"add", externalPort, protocol, internalClient, description, leaseDuration})
	if len(m.addErrs) == 0 {
		return nil
	}
	refusal := m.addErrs[0]
	m.addErrs = m.addErrs[1:]
	return refusal
}

func (m *mockUPnPIGD) GetSpecificPortMappingEntryCtx(
	_ context.Context,
	_ string,
	_ uint16,
	_ string,
) (uint16, string, bool, string, uint32, error) {
	return 0, m.entry.client, true, m.entry.description, 0, m.entry.err
}

func (m *mockUPnPIGD) DeletePortMappingCtx(
	_ context.Context,
	_ string,
	externalPort uint16,
	protocol string,
) error {
	m.asked = append(m.asked, upnpAsked{action: "delete", port: externalPort, protocol: protocol})
	return m.deleteErr
}

const homeRouter = "192.168.1.1"

var home = network{client: ownIP, gateway: homeRouter}

type surroundings struct {
	ips      []string
	found    []internetGateway
	err      error
	searches int
}

func athome(
	igds ...upnpIGD,
) *surroundings {
	s := &surroundings{ips: []string{"10.0.0.4", ownIP}}
	s.reach(homeRouter, igds...)
	return s
}

func (s *surroundings) reach(
	router string,
	igds ...upnpIGD,
) {
	s.found = nil
	for _, igd := range igds {
		s.found = append(s.found, internetGateway{upnpIGD: igd, network: network{client: ownIP, gateway: router}})
	}
}

func (s *surroundings) search(
	context.Context,
) ([]internetGateway, error) {
	s.searches++
	return s.found, s.err
}

func (s *surroundings) addresses() ([]string, error) {
	return s.ips, s.err
}

func upnpThrough(
	igds ...upnpIGD,
) *upnpStrategy {
	return upnpIn(athome(igds...))
}

func upnpIn(
	around *surroundings,
) *upnpStrategy {
	return &upnpStrategy{
		discover: around.search,
		localIPs: around.addresses,
		now:      time.Now,
		added:    newGrants(),
	}
}

var (
	errNetwork = errors.New("network gone")
	errRefused = errors.New("not authorized")
)

func upnpWithoutNetwork() *upnpStrategy {
	return upnpIn(&surroundings{err: errNetwork})
}

func TestNewUPnP(
	t *testing.T,
) {
	s, isUPnP := NewUPnP().(*upnpStrategy)

	require.True(t, isUPnP)
	assert.Equal(t, "UPnP", s.Name())
	assert.NotNil(t, s.discover)
	assert.NotNil(t, s.localIPs)
}

func TestUPnP_Available(
	t *testing.T,
) {
	assert.True(t, upnpThrough(&mockUPnPIGD{}).Available(t.Context()))
	assert.False(t, upnpThrough().Available(t.Context()))
	assert.False(t, upnpWithoutNetwork().Available(t.Context()))
}

func TestUPnP_Forward(
	t *testing.T,
) {
	add := func(protocol string, seconds uint32) upnpAsked {
		return upnpAsked{"add", 8080, protocol, ownIP, "quiver", seconds}
	}
	conflict := fault(718)
	testCases := []struct {
		name     string
		protocol netbridge.Protocol
		lease    time.Duration
		addErrs  []error
		want     time.Duration
		wantErrs []error
		inDoubt  bool
		asked    []upnpAsked
	}{
		{name: "tcp", protocol: netbridge.ProtocolTCP, lease: time.Hour, want: time.Hour, asked: []upnpAsked{add("TCP", 3600)}},
		{name: "udp", protocol: netbridge.ProtocolUDP, lease: 30 * time.Minute, want: 30 * time.Minute, asked: []upnpAsked{add("UDP", 1800)}},
		{name: "both", protocol: netbridge.ProtocolTCPUDP, lease: time.Hour, want: time.Hour, asked: []upnpAsked{add("TCP", 3600), add("UDP", 3600)}},
		{name: "never the permanent lease that zero means", protocol: netbridge.ProtocolTCP, lease: time.Millisecond, want: time.Second, asked: []upnpAsked{add("TCP", 1)}},
		{name: "at most the week a router accepts", protocol: netbridge.ProtocolTCP, lease: 1000 * time.Hour, want: 168 * time.Hour, asked: []upnpAsked{add("TCP", 604800)}},
		{
			name: "refused", protocol: netbridge.ProtocolTCP, lease: time.Hour, addErrs: []error{conflict},
			wantErrs: []error{conflict}, asked: []upnpAsked{add("TCP", 3600)},
		},
		{
			name: "one of both", protocol: netbridge.ProtocolTCPUDP, lease: time.Hour, addErrs: []error{nil, conflict},
			wantErrs: []error{conflict}, inDoubt: true, asked: []upnpAsked{add("TCP", 3600), add("UDP", 3600)},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			igd := &mockUPnPIGD{addErrs: tc.addErrs}

			granted, err := upnpThrough(igd).Forward(t.Context(), 8080, tc.protocol, tc.lease)

			assertRefusedFor(t, err, tc.wantErrs, tc.inDoubt)
			assert.Equal(t, tc.want, granted)
			assert.Equal(t, tc.asked, igd.asked)
		})
	}
}

func TestUPnP_Reverse_TakesBackOnlyWhatIsItsOwn(
	t *testing.T,
) {
	deleted := []upnpAsked{{action: "delete", port: 8080, protocol: "TCP"}, {action: "delete", port: 8080, protocol: "UDP"}}
	testCases := []struct {
		name      string
		entry     upnpEntry
		deleteErr error
		wantErr   error
		asked     []upnpAsked
	}{
		{name: "its own", entry: upnpEntry{client: ownIP, description: "quiver"}, asked: deleted},
		{name: "its own, from another address of this computer", entry: upnpEntry{client: "10.0.0.4", description: "Quiver (TCP)"}, asked: deleted},
		{name: "another device's", entry: upnpEntry{client: "192.168.1.7", description: "quiver"}},
		{name: "another program's on this computer", entry: upnpEntry{client: ownIP, description: "Skype"}},
		{name: "nobody's", entry: upnpEntry{err: fault(714)}},
		{name: "a router that doesn't say whose", entry: upnpEntry{err: errNetwork}, wantErr: errNetwork},
		{name: "gone meanwhile", entry: upnpEntry{client: ownIP, description: "quiver"}, deleteErr: fault(714), asked: deleted},
		{name: "refused", entry: upnpEntry{client: ownIP, description: "quiver"}, deleteErr: errNetwork, wantErr: errNetwork, asked: deleted},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			igd := &mockUPnPIGD{entry: tc.entry, deleteErr: tc.deleteErr}

			err := upnpThrough(igd).Reverse(t.Context(), 8080, netbridge.ProtocolTCPUDP)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.asked, igd.asked)
		})
	}
}

func always(
	at time.Time,
) func() time.Time {
	return func() time.Time { return at }
}

func TestUPnP_Reverse_ARouterThatDoesNotSayWhose(
	t *testing.T,
) {
	deletes := func(protocol string) upnpAsked { return upnpAsked{action: "delete", port: 8080, protocol: protocol} }
	testCases := []struct {
		name      string
		protocol  netbridge.Protocol
		addErrs   []error
		passed    time.Duration
		deleteErr error
		wantErr   error
		asked     []upnpAsked
	}{
		{name: "what it added itself", protocol: netbridge.ProtocolTCPUDP, passed: 59 * time.Minute, asked: []upnpAsked{deletes("TCP"), deletes("UDP")}},
		{name: "what it added is over", protocol: netbridge.ProtocolTCPUDP, passed: time.Hour, wantErr: errNetwork},
		{name: "only the protocol it added", protocol: netbridge.ProtocolTCP, wantErr: errNetwork, asked: []upnpAsked{deletes("TCP")}},
		{name: "what the router refused to add", protocol: netbridge.ProtocolTCPUDP, addErrs: []error{fault(718), nil}, wantErr: errNetwork, asked: []upnpAsked{deletes("UDP")}},
		{name: "a deletion that is refused", protocol: netbridge.ProtocolTCP, deleteErr: errRefused, wantErr: errRefused, asked: []upnpAsked{deletes("TCP")}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			igd := &mockUPnPIGD{addErrs: tc.addErrs, entry: upnpEntry{err: errNetwork}, deleteErr: tc.deleteErr}
			s := upnpThrough(igd)
			began := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
			s.now = always(began)
			_, _ = s.Forward(t.Context(), 8080, tc.protocol, time.Hour)
			igd.asked = nil
			s.now = always(began.Add(tc.passed))

			err := s.Reverse(t.Context(), 8080, netbridge.ProtocolTCPUDP)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.asked, igd.asked)
		})
	}
}

func TestUPnP_Reverse_OnAnotherNetworkNothingIsItsOwn(
	t *testing.T,
) {
	testCases := []struct {
		name string
		move func(around *surroundings, elsewhere upnpIGD)
	}{
		{name: "this computer has another address", move: func(around *surroundings, elsewhere upnpIGD) {
			around.reach(homeRouter, elsewhere)
			around.ips = []string{"172.16.0.9"}
		}},
		{name: "the same address behind another router", move: func(around *surroundings, elsewhere upnpIGD) {
			around.reach("192.168.1.254", elsewhere)
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			elsewhere := &mockUPnPIGD{entry: upnpEntry{err: errNetwork}}
			around := athome(&mockUPnPIGD{})
			s := upnpIn(around)
			_, err := s.Forward(t.Context(), 8080, netbridge.ProtocolTCP, time.Hour)
			require.NoError(t, err)

			tc.move(around, elsewhere)
			require.True(t, s.Available(t.Context()))

			require.ErrorIs(t, s.Reverse(t.Context(), 8080, netbridge.ProtocolTCP), errNetwork)
			assert.Empty(t, elsewhere.asked)
		})
	}
}

func TestUPnP_SearchesAgainOnlyWhenItsAddressIsAnother(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		ips      []string
		searches int
		client   string
	}{
		{name: "the same address", ips: []string{"10.0.0.4", ownIP}, searches: 1, client: ownIP},
		{name: "another address", ips: []string{"172.16.0.9"}, searches: 2, client: "172.16.0.9"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			igd := &mockUPnPIGD{}
			around := athome(igd)
			s := upnpIn(around)
			require.True(t, s.Available(t.Context()))
			around.ips = tc.ips

			_, err := s.Forward(t.Context(), 8080, netbridge.ProtocolTCP, time.Hour)
			require.NoError(t, err)
			_, err = s.Forward(t.Context(), 8080, netbridge.ProtocolTCP, time.Hour)
			require.NoError(t, err)

			asked := upnpAsked{"add", 8080, "TCP", tc.client, "quiver", 3600}
			assert.Equal(t, []upnpAsked{asked, asked}, igd.asked)
			assert.Equal(t, tc.searches, around.searches)
		})
	}
}

func TestUPnP_AfterAnOpeningThatFailed_SearchesOnlyWhenTheRouterWasSilent(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		failure  error
		searches int
	}{
		{name: "a router that refuses", failure: fault(718), searches: 1},
		{name: "a router that is silent", failure: errNetwork, searches: 2},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			around := athome(&mockUPnPIGD{addErrs: []error{tc.failure}, entry: upnpEntry{err: fault(noSuchEntry)}})
			s := upnpIn(around)

			_, err := s.Forward(t.Context(), 8080, netbridge.ProtocolTCP, time.Hour)
			require.ErrorIs(t, err, tc.failure)
			require.NoError(t, s.Reverse(t.Context(), 8080, netbridge.ProtocolTCP))

			assert.Equal(t, tc.searches, around.searches)
		})
	}
}

func TestUPnP_AGatewayThatDoesNotSayWhichAddressItSees(
	t *testing.T,
) {
	igd := &mockUPnPIGD{}
	around := &surroundings{ips: []string{ownIP}, found: []internetGateway{{upnpIGD: igd, network: network{client: "<nil>", gateway: homeRouter}}}}

	_, err := upnpIn(around).Forward(t.Context(), 8080, netbridge.ProtocolTCP, time.Hour)

	require.NoError(t, err)
	assert.Equal(t, []upnpAsked{{"add", 8080, "TCP", ownIP, "quiver", 3600}}, igd.asked)
}

func TestUPnP_OfSeveralTheFirstThatAnsweredIsAsked(
	t *testing.T,
) {
	first, second := &mockUPnPIGD{}, &mockUPnPIGD{}

	_, err := upnpThrough(first, second).Forward(t.Context(), 8080, netbridge.ProtocolTCP, time.Hour)

	require.NoError(t, err)
	assert.Len(t, first.asked, 1)
	assert.Empty(t, second.asked)
}

func TestUPnP_Reverse_WhatWasTakenBackIsNoLongerItsOwn(
	t *testing.T,
) {
	igd := &mockUPnPIGD{entry: upnpEntry{err: errNetwork}}
	s := upnpThrough(igd)
	_, err := s.Forward(t.Context(), 8080, netbridge.ProtocolTCP, time.Hour)
	require.NoError(t, err)

	require.NoError(t, s.Reverse(t.Context(), 8080, netbridge.ProtocolTCP))
	require.ErrorIs(t, s.Reverse(t.Context(), 8080, netbridge.ProtocolTCP), errNetwork)
}

func TestUPnP_WhatCannotBeAsked(
	t *testing.T,
) {
	igd := &mockUPnPIGD{entry: upnpEntry{client: ownIP, description: "quiver"}}
	addressless := upnpThrough(igd)
	addressless.localIPs = upnpWithoutNetwork().localIPs
	testCases := []struct {
		name string
		s    *upnpStrategy
		port int
		want error
	}{
		{name: "no network", s: upnpWithoutNetwork(), port: 8080, want: errNetwork},
		{name: "no gateway", s: upnpThrough(), port: 8080, want: ErrNoIGD},
		{name: "no address of its own", s: addressless, port: 8080, want: errNetwork},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.s.Forward(t.Context(), tc.port, netbridge.ProtocolTCP, time.Hour)

			assertRefusedFor(t, err, []error{tc.want}, false)
			require.ErrorIs(t, tc.s.Reverse(t.Context(), tc.port, netbridge.ProtocolTCP), tc.want)
			assert.Empty(t, igd.asked)
		})
	}
}

func TestUPnP_PortOutOfRange(
	t *testing.T,
) {
	igd := &mockUPnPIGD{}
	s := upnpThrough(igd)

	_, err := s.Forward(t.Context(), 70000, netbridge.ProtocolTCP, time.Hour)

	require.Error(t, err)
	require.Error(t, s.Reverse(t.Context(), 0, netbridge.ProtocolTCP))
	assert.Empty(t, igd.asked)
}

func TestUPnPProtocols_Unknown(
	t *testing.T,
) {
	assert.Empty(t, upnpProtocols("unknown"))
}

func TestDiscoverIGDs_EndsWithItsContext(
	t *testing.T,
) {
	over, cancel := context.WithCancel(t.Context())
	cancel()

	found, _ := discoverIGDs(over)

	assert.Empty(t, found)
}

func TestGetLocalIPs_LeavesLoopbackOut(
	t *testing.T,
) {
	ips, err := getLocalIPs()

	assert.Equal(t, err == nil, len(ips) > 0)
	assert.NotContains(t, ips, "127.0.0.1")
}
