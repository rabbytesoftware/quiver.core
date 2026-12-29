package transports

import (
	"net"
	"os"
	"runtime"
	"syscall"
)

// SetChmod replaces the chmod function used by socketTransport for testing.
// Returns a restore function the caller must defer.
func SetChmod(fn func(string, os.FileMode) error) func() {
	prev := chmod
	chmod = fn
	return func() { chmod = prev }
}

func BacklogFull() error {
	if runtime.GOOS == "windows" {
		return syscall.Errno(10035)
	}
	return syscall.EAGAIN
}

type Seams struct {
	Dial func(
		network string,
		address string,
	) (net.Conn, error)
	Listen func(
		network string,
		address string,
	) (net.Listener, error)
	Remove func(
		path string,
	) error
}

func UsualSeams() Seams {
	return Seams{Dial: net.Dial, Listen: net.Listen, Remove: os.Remove}
}

func NewSocketWith(
	path string,
	seams Seams,
) Transport {
	return &socketTransport{path: path, dial: seams.Dial, listen: seams.Listen, remove: seams.Remove}
}
