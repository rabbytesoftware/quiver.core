package gateway

import (
	"net"
	"sync"
)

type loan struct {
	lender   *Lender
	returned chan struct{}
	end      sync.Once
}

func (l *loan) Accept() (net.Conn, error) {
	return l.lender.next(l.returned)
}

func (l *loan) Addr() net.Addr {
	return l.lender.Addr()
}

func (l *loan) Close() error {
	l.end.Do(func() { close(l.returned) })
	return nil
}
