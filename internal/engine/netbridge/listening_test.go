package netbridge_test

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainNetbridge "github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge"
)

func TestMayListen(
	t *testing.T,
) {
	free := freePorts(t, 1)[0]
	for _, protocol := range []domainNetbridge.Protocol{domainNetbridge.ProtocolTCP, domainNetbridge.ProtocolUDP, domainNetbridge.ProtocolTCPUDP} {
		assert.True(t, netbridge.MayListen(free, protocol), protocol)
		assert.False(t, netbridge.IsListenedOn(free, protocol), protocol)
	}
}

func TestIsListenedOn(
	t *testing.T,
) {
	testCases := []struct {
		family  string
		address string
	}{
		{"", ":0"}, {"4", "0.0.0.0:0"}, {"4", "127.0.0.1:0"}, {"6", "[::]:0"}, {"6", "[::1]:0"},
	}
	for _, tc := range testCases {
		t.Run(tc.family+" "+tc.address, func(t *testing.T) {
			skipWithoutFamily(t, tc.family)
			tcpPort, udpPort := listenWithBoth(t, tc.family, tc.address)

			assert.True(t, netbridge.IsListenedOn(tcpPort, domainNetbridge.ProtocolTCP))
			assert.True(t, netbridge.IsListenedOn(tcpPort, domainNetbridge.ProtocolTCPUDP))
			assert.True(t, netbridge.IsListenedOn(udpPort, domainNetbridge.ProtocolUDP))
			assert.True(t, netbridge.IsListenedOn(udpPort, domainNetbridge.ProtocolTCPUDP))
		})
	}
}

func skipWithoutFamily(
	t *testing.T,
	family string,
) {
	t.Helper()
	if family != "6" {
		return
	}
	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("this machine can't listen on IPv6: %v", err)
	}
	require.NoError(t, listener.Close())
}

func listenWithBoth(
	t *testing.T,
	family string,
	address string,
) (tcpPort, udpPort int) {
	t.Helper()
	listener, err := net.Listen("tcp"+family, address)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, listener.Close()) })
	connection, err := net.ListenPacket("udp"+family, address)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, connection.Close()) })
	return listener.Addr().(*net.TCPAddr).Port, connection.LocalAddr().(*net.UDPAddr).Port
}

func TestMayListen_AProgramListensAlready(
	t *testing.T,
) {
	tcpPort, udpPort := listenWithBoth(t, "", ":0")

	assert.False(t, netbridge.MayListen(tcpPort, domainNetbridge.ProtocolTCP))
	assert.False(t, netbridge.MayListen(udpPort, domainNetbridge.ProtocolUDP))
}

func TestIsTaken_SaysNothingWithoutPermission(
	t *testing.T,
) {
	inUse := errors.New("address already in use")
	testCases := []struct {
		name     string
		local    error
		anyOther error
		want     bool
	}{
		{"every address can be had", nil, nil, false},
		{"a local address needs more rights", fs.ErrPermission, nil, false},
		{"every address needs more rights", fs.ErrPermission, fs.ErrPermission, false},
		{"a local address is in use", inUse, nil, true},
		{"a local address is in use and the others need more rights", inUse, fs.ErrPermission, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			answers := map[string]error{"127.0.0.1:80": tc.local, ":80": tc.anyOther, "0.0.0.0:80": tc.anyOther, "[::]:80": tc.anyOther, "[::1]:80": tc.anyOther}

			assert.Equal(t, tc.want, netbridge.IsTaken(answering(answers), 80))
		})
	}
}

func answering(
	answers map[string]error,
) func(string, string) error {
	return func(_, address string) error { return answers[address] }
}

func TestIsAnswered(
	t *testing.T,
) {
	tcpPort, _ := listenWithBoth(t, "", ":0")

	assert.False(t, netbridge.IsAnswered("4", fmt.Sprintf("127.0.0.1:%d", freePorts(t, 1)[0])))
	for _, at := range []struct{ family, address string }{
		{"", ":%d"}, {"4", "0.0.0.0:%d"}, {"4", "127.0.0.1:%d"}, {"6", "[::]:%d"}, {"6", "[::1]:%d"},
	} {
		t.Run(at.family+" "+at.address, func(t *testing.T) {
			skipWithoutFamily(t, at.family)

			assert.True(t, netbridge.IsAnswered(at.family, fmt.Sprintf(at.address, tcpPort)))
		})
	}
}
