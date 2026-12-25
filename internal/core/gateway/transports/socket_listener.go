package transports

import (
	"errors"
	"io"
	"net"
	"os"
)

type socketListener struct {
	net.Listener
	path      string
	boundInfo os.FileInfo
	claim     io.Closer
}

func (l *socketListener) Close() error {
	err := l.Listener.Close()
	if current, statErr := os.Stat(l.path); statErr == nil && os.SameFile(l.boundInfo, current) {
		_ = os.Remove(l.path)
	}
	return errors.Join(err, l.claim.Close())
}
