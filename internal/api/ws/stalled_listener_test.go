package ws_test

import (
	"net"
	"sync"
)

type stalledListener struct {
	net.Listener
	reached chan struct{}
	on      chan struct{}
	goOn    func()
}

func newStalledListener(
	inner net.Listener,
) *stalledListener {
	on := make(chan struct{})
	return &stalledListener{
		Listener: inner,
		reached:  make(chan struct{}),
		on:       on,
		goOn:     sync.OnceFunc(func() { close(on) }),
	}
}

func (l *stalledListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &stalledConn{Conn: conn, reach: sync.OnceFunc(func() { close(l.reached) }), on: l.on}, nil
}
