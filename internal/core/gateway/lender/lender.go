package lender

import (
	"net"
	"sync"
)

type Lender interface {
	net.Listener
	Lend() net.Listener
}

type lender struct {
	net.Listener
	arrivals chan func() (net.Conn, error)
	closing  chan struct{}
	over     chan struct{}
	begin    sync.Once
	end      sync.Once
}

func New(
	listener net.Listener,
) Lender {
	return &lender{
		Listener: listener,
		arrivals: make(chan func() (net.Conn, error)),
		closing:  make(chan struct{}),
		over:     make(chan struct{}),
	}
}

func (l *lender) Lend() net.Listener {
	return &loan{lender: l, returned: make(chan struct{})}
}

func (l *lender) Accept() (net.Conn, error) {
	return l.next(nil)
}

func (l *lender) Close() error {
	var err error
	l.end.Do(func() { err = l.shut() })
	return err
}

func (l *lender) shut() error {
	close(l.closing)
	err := l.Listener.Close()
	l.begin.Do(func() { close(l.over) })
	<-l.over
	return err
}

func (l *lender) next(
	returned <-chan struct{},
) (net.Conn, error) {
	l.begin.Do(func() { go l.receive() })
	select {
	case <-l.closing:
		return nil, net.ErrClosed
	case <-returned:
		return nil, net.ErrClosed
	case next := <-l.arrivals:
		return next()
	}
}

func (l *lender) receive() {
	defer close(l.over)
	for l.pass(l.Listener.Accept()) {
	}
}

func (l *lender) pass(
	conn net.Conn,
	err error,
) bool {
	select {
	case l.arrivals <- func() (net.Conn, error) { return conn, err }:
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
