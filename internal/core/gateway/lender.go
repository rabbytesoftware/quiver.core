package gateway

import (
	"net"
	"sync"
)

type Lender struct {
	net.Listener
	arrivals chan arrival
	closing  chan struct{}
	over     chan struct{}
	begin    sync.Once
	end      sync.Once
}

func NewLender(
	listener net.Listener,
) *Lender {
	return &Lender{
		Listener: listener,
		arrivals: make(chan arrival),
		closing:  make(chan struct{}),
		over:     make(chan struct{}),
	}
}

func (l *Lender) Lend() net.Listener {
	return &loan{lender: l, returned: make(chan struct{})}
}

func (l *Lender) Accept() (net.Conn, error) {
	return l.next(nil)
}

func (l *Lender) Close() error {
	var err error
	l.end.Do(func() { err = l.shut() })
	return err
}

func (l *Lender) shut() error {
	close(l.closing)
	err := l.Listener.Close()
	l.begin.Do(func() { close(l.over) })
	<-l.over
	return err
}

func (l *Lender) next(
	returned <-chan struct{},
) (net.Conn, error) {
	l.begin.Do(func() { go l.receive() })
	select {
	case <-l.closing:
		return nil, net.ErrClosed
	case <-returned:
		return nil, net.ErrClosed
	case next := <-l.arrivals:
		return next.conn, next.err
	}
}

func (l *Lender) receive() {
	defer close(l.over)
	for l.pass(l.Listener.Accept()) {
	}
}

func (l *Lender) pass(
	conn net.Conn,
	err error,
) bool {
	select {
	case l.arrivals <- arrival{conn: conn, err: err}:
		return true
	case <-l.closing:
		refuse(conn)
		return false
	}
}

func refuse(
	conn net.Conn,
) {
	if conn == nil {
		return
	}
	_ = conn.Close()
}
