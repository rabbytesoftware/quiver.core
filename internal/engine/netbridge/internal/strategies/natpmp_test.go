package strategies

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	natpmp "github.com/jackpal/go-nat-pmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

type addPortMappingCall struct {
	protocol     string
	internalPort int
	externalPort int
	lifetime     int
}

type natpmpAnswer struct {
	port     uint16
	lifetime uint32
	err      error
}

type mockNATPMPClient struct {
	addressErr error
	answers    []natpmpAnswer
	calls      []addPortMappingCall
}

func (m *mockNATPMPClient) GetExternalAddress() (*natpmp.GetExternalAddressResult, error) {
	return &natpmp.GetExternalAddressResult{}, m.addressErr
}

func (m *mockNATPMPClient) AddPortMapping(
	protocol string,
	internalPort int,
	externalPort int,
	lifetime int,
) (*natpmp.AddPortMappingResult, error) {
	m.calls = append(m.calls, addPortMappingCall{protocol, internalPort, externalPort, lifetime})
	answer := natpmpAnswer{port: uint16(externalPort), lifetime: uint32(lifetime)}
	if len(m.answers) > 0 {
		answer, m.answers = m.answers[0], m.answers[1:]
	}
	if answer.err != nil {
		return nil, answer.err
	}
	return &natpmp.AddPortMappingResult{MappedExternalPort: answer.port, PortMappingLifetimeInSeconds: answer.lifetime}, nil
}

func natpmpThrough(
	client *mockNATPMPClient,
) *natpmpStrategy {
	return &natpmpStrategy{
		gateway:   func() (net.IP, error) { return net.ParseIP("192.168.1.1"), nil },
		newClient: func(net.IP) natpmpClient { return client },
	}
}

var errGateway = errors.New("no gateway")

func natpmpWithoutGateway() *natpmpStrategy {
	return &natpmpStrategy{gateway: func() (net.IP, error) { return nil, errGateway }}
}

func TestNewNATPMP(
	t *testing.T,
) {
	s, isNATPMP := NewNATPMP().(*natpmpStrategy)

	require.True(t, isNATPMP)
	assert.Equal(t, "NAT-PMP", s.Name())
	assert.NotNil(t, s.gateway)
	assert.NotNil(t, s.newClient)
}

func TestNATPMP_Available(
	t *testing.T,
) {
	testCases := []struct {
		name string
		s    *natpmpStrategy
		want bool
	}{
		{name: "no gateway", s: natpmpWithoutGateway()},
		{name: "a gateway that doesn't speak it", s: natpmpThrough(&mockNATPMPClient{addressErr: errGateway})},
		{name: "a gateway that does", s: natpmpThrough(&mockNATPMPClient{}), want: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.s.Available(t.Context()))
		})
	}
}

func TestNATPMP_Forward(
	t *testing.T,
) {
	refusal := errors.New("not authorized")
	open := func(protocol string, seconds int) addPortMappingCall {
		return addPortMappingCall{protocol, 8080, 8080, seconds}
	}
	giveBack := addPortMappingCall{"tcp", 8080, 0, 0}
	testCases := []struct {
		name     string
		protocol netbridge.Protocol
		lease    time.Duration
		answers  []natpmpAnswer
		want     time.Duration
		wantErrs []error
		inDoubt  bool
		calls    []addPortMappingCall
	}{
		{name: "tcp", protocol: netbridge.ProtocolTCP, lease: time.Hour, want: time.Hour, calls: []addPortMappingCall{open("tcp", 3600)}},
		{name: "udp", protocol: netbridge.ProtocolUDP, lease: time.Hour, want: time.Hour, calls: []addPortMappingCall{open("udp", 3600)}},
		{name: "both", protocol: netbridge.ProtocolTCPUDP, lease: time.Hour, want: time.Hour, calls: []addPortMappingCall{open("tcp", 3600), open("udp", 3600)}},
		{
			name: "less than was asked, and less for one of them", protocol: netbridge.ProtocolTCPUDP, lease: time.Hour,
			answers: []natpmpAnswer{{port: 8080, lifetime: 1200}, {port: 8080, lifetime: 600}},
			want:    10 * time.Minute, calls: []addPortMappingCall{open("tcp", 3600), open("udp", 3600)},
		},
		{
			name: "never the deletion that zero means", protocol: netbridge.ProtocolTCP, lease: time.Millisecond,
			want: time.Second, calls: []addPortMappingCall{open("tcp", 1)},
		},
		{
			name: "refused or never answered", protocol: netbridge.ProtocolTCP, lease: time.Hour, answers: []natpmpAnswer{{err: refusal}},
			wantErrs: []error{refusal}, inDoubt: true, calls: []addPortMappingCall{open("tcp", 3600)},
		},
		{
			name: "another port is given back", protocol: netbridge.ProtocolTCP, lease: time.Hour, answers: []natpmpAnswer{{port: 41000, lifetime: 3600}},
			wantErrs: []error{ErrOtherPort}, calls: []addPortMappingCall{open("tcp", 3600), giveBack},
		},
		{
			name: "another port that can't be given back", protocol: netbridge.ProtocolTCP, lease: time.Hour,
			answers:  []natpmpAnswer{{port: 41000, lifetime: 3600}, {err: refusal}},
			wantErrs: []error{ErrOtherPort, refusal}, inDoubt: true, calls: []addPortMappingCall{open("tcp", 3600), giveBack},
		},
		{
			name: "for no time at all", protocol: netbridge.ProtocolTCP, lease: time.Hour, answers: []natpmpAnswer{{port: 8080}},
			wantErrs: []error{ErrNoTime}, calls: []addPortMappingCall{open("tcp", 3600)},
		},
		{
			name: "one of both", protocol: netbridge.ProtocolTCPUDP, lease: time.Hour, answers: []natpmpAnswer{{port: 8080, lifetime: 3600}, {port: 8080}},
			wantErrs: []error{ErrNoTime}, inDoubt: true, calls: []addPortMappingCall{open("tcp", 3600), open("udp", 3600)},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := &mockNATPMPClient{answers: tc.answers}

			granted, err := natpmpThrough(client).Forward(t.Context(), 8080, tc.protocol, tc.lease)

			assertRefusedFor(t, err, tc.wantErrs, tc.inDoubt)
			assert.Equal(t, tc.want, granted)
			assert.Equal(t, tc.calls, client.calls)
		})
	}
}

func assertRefusedFor(
	t *testing.T,
	err error,
	reasons []error,
	inDoubt bool,
) {
	t.Helper()
	assert.Equal(t, len(reasons) > 0, err != nil, "%v", err)
	assert.Equal(t, inDoubt, errors.Is(err, ErrInDoubt), "%v", err)
	for _, reason := range reasons {
		require.ErrorIs(t, err, reason)
	}
}

func TestNATPMP_Reverse(
	t *testing.T,
) {
	refusal := errors.New("not authorized")
	client := &mockNATPMPClient{answers: []natpmpAnswer{{}, {err: refusal}}}
	s := natpmpThrough(client)

	require.NoError(t, s.Reverse(t.Context(), 8080, netbridge.ProtocolTCP))
	require.ErrorIs(t, s.Reverse(t.Context(), 8080, netbridge.ProtocolUDP), refusal)
	require.NoError(t, s.Reverse(t.Context(), 9090, netbridge.ProtocolTCPUDP))

	assert.Equal(t, []addPortMappingCall{
		{"tcp", 8080, 0, 0}, {"udp", 8080, 0, 0}, {"tcp", 9090, 0, 0}, {"udp", 9090, 0, 0},
	}, client.calls)
}

func TestNATPMP_WithoutAGateway(
	t *testing.T,
) {
	s := natpmpWithoutGateway()

	_, err := s.Forward(t.Context(), 8080, netbridge.ProtocolTCP, time.Hour)

	assertRefusedFor(t, err, []error{errGateway}, false)
	require.ErrorIs(t, s.Reverse(t.Context(), 8080, netbridge.ProtocolTCP), errGateway)
}

func TestNATPMP_ContextThatIsOver_AsksNothing(
	t *testing.T,
) {
	client := &mockNATPMPClient{}
	s := natpmpThrough(client)
	over, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.Forward(over, 8080, netbridge.ProtocolTCPUDP, time.Hour)

	assertRefusedFor(t, err, []error{context.Canceled}, false)
	require.ErrorIs(t, s.Reverse(over, 8080, netbridge.ProtocolTCPUDP), context.Canceled)
	assert.Empty(t, client.calls)
}

func TestNATPMPProtocols_Unknown(
	t *testing.T,
) {
	assert.Empty(t, natpmpProtocols("unknown"))
}

func TestNatpmpNewClient_SilentGatewayTimesOutQuickly(
	t *testing.T,
) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5351})
	if err != nil {
		t.Skipf("NAT-PMP port is not free here: %v", err)
	}
	defer func() { _ = conn.Close() }()
	started := time.Now()

	_, err = natpmpNewClient(net.IPv4(127, 0, 0, 1)).GetExternalAddress()

	require.Error(t, err)
	assert.Less(t, time.Since(started), 20*time.Second)
}
