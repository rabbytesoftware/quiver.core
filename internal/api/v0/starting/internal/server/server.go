package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

const headerTimeout = 30 * time.Second

type Server interface {
	End(
		ctx context.Context,
	) error
}

type server struct {
	listener net.Listener
	server   *http.Server
	open     sync.WaitGroup
	over     chan error
}

func Serve(
	listener net.Listener,
	handler http.Handler,
) Server {
	s := &server{listener: listener, over: make(chan error, 1)}
	s.server = &http.Server{Handler: handler, ReadHeaderTimeout: headerTimeout, ConnState: s.count}
	s.server.SetKeepAlivesEnabled(false)
	go func() { s.over <- s.server.Serve(listener) }()
	return s
}

func (s *server) End(
	ctx context.Context,
) error {
	closed := unlessClosed(s.listener.Close())
	served := unlessClosed(<-s.over)
	return errors.Join(closed, served, s.drain(ctx))
}

func unlessClosed(
	err error,
) error {
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (s *server) drain(
	ctx context.Context,
) error {
	drained := make(chan struct{})
	go func() {
		s.open.Wait()
		close(drained)
	}()
	select {
	case <-drained:
		return nil
	case <-ctx.Done():
	}
	err := s.server.Close()
	<-drained
	return errors.Join(ctx.Err(), err)
}

func (s *server) count(
	_ net.Conn,
	state http.ConnState,
) {
	switch state {
	case http.StateNew:
		s.open.Add(1)
	case http.StateClosed, http.StateHijacked:
		s.open.Done()
	case http.StateActive, http.StateIdle:
	}
}
