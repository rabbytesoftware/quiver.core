package netbridge

import (
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
)

const answerTimeout = 250 * time.Millisecond

func isListenedOn(
	number int,
	protocol netbridge.Protocol,
) bool {
	return slices.ContainsFunc(listensWith(protocol), func(listen listenFn) bool { return isTaken(listen, number) })
}

func mayListen(
	number int,
	protocol netbridge.Protocol,
) bool {
	address := net.JoinHostPort("", strconv.Itoa(number))
	return !slices.ContainsFunc(listensWith(protocol), func(listen listenFn) bool { return listen("", address) != nil })
}

func listensWith(
	protocol netbridge.Protocol,
) []listenFn {
	if protocol.IsTCP() {
		return []listenFn{listenTCP}
	}
	if protocol.IsUDP() {
		return []listenFn{listenUDP}
	}
	return []listenFn{listenTCP, listenUDP}
}

func isTaken(
	listen listenFn,
	number int,
) bool {
	addresses := []listeningAddress{
		{"", ""}, {"4", "0.0.0.0"}, {"4", "127.0.0.1"}, {"6", "::"}, {"6", "::1"},
	}
	return slices.ContainsFunc(addresses, func(at listeningAddress) bool {
		err := listen(at.family, net.JoinHostPort(at.host, strconv.Itoa(number)))
		return err != nil && !errors.Is(err, fs.ErrPermission) && listen(at.family, net.JoinHostPort(at.host, "0")) == nil
	})
}

func listenTCP(
	family string,
	address string,
) error {
	listener, err := net.Listen("tcp"+family, address)
	if errors.Is(err, fs.ErrPermission) && isAnswered(family, address) {
		return syscall.EADDRINUSE
	}
	if err != nil {
		return err
	}
	return listener.Close()
}

func isAnswered(
	family string,
	address string,
) bool {
	connection, err := net.DialTimeout("tcp"+family, address, answerTimeout)
	if err != nil {
		return false
	}
	err = connection.Close()
	if err != nil {
		slog.Debug("netbridge: connection to a local port not closed", "address", address, "err", err)
	}
	return true
}

func listenUDP(
	family string,
	address string,
) error {
	connection, err := net.ListenPacket("udp"+family, address)
	if err != nil {
		return err
	}
	return connection.Close()
}
