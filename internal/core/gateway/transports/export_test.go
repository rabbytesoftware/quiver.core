package transports

import (
	"net"
	"os"
)

// SetChmod replaces the chmod function used by socketTransport for testing.
// Returns a restore function the caller must defer.
func SetChmod(fn func(string, os.FileMode) error) func() {
	prev := chmod
	chmod = fn
	return func() { chmod = prev }
}

func NewHeldSocket(
	path string,
	listen func(
		network string,
		address string,
	) (net.Listener, error),
	remove func(
		path string,
	) error,
) Transport {
	return &socketTransport{path: path, listen: listen, remove: remove}
}
