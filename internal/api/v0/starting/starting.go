package starting

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

const headerTimeout = 30 * time.Second

type Notice struct {
	reason   atomic.Value
	listener net.Listener
	server   *http.Server
	open     sync.WaitGroup
	over     chan error
}

func Give(
	listener net.Listener,
	reason string,
) *Notice {
	notice := newNotice(listener, reason)
	notice.serve(newRouter(notice.said, ""))
	return notice
}

func GiveLocal(
	listener net.Listener,
	reason string,
	startedBy string,
	system usecases.SystemUsecase,
) *Notice {
	notice := newNotice(listener, reason)
	router := newRouter(notice.said, startedBy)
	addShutdown(router, system)
	notice.serve(router)
	return notice
}

func newNotice(
	listener net.Listener,
	reason string,
) *Notice {
	notice := &Notice{listener: listener, over: make(chan error, 1)}
	notice.Say(reason)
	return notice
}

func (n *Notice) Say(
	reason string,
) {
	n.reason.Store(reason)
}

func (n *Notice) said() string {
	return n.reason.Load().(string)
}

func (n *Notice) End(
	ctx context.Context,
) error {
	if n.listener == nil {
		return nil
	}
	closed := unlessClosed(n.listener.Close())
	served := unlessClosed(<-n.over)
	return errors.Join(closed, served, n.drain(ctx))
}

func unlessClosed(
	err error,
) error {
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (n *Notice) drain(
	ctx context.Context,
) error {
	drained := make(chan struct{})
	go func() {
		n.open.Wait()
		close(drained)
	}()
	select {
	case <-drained:
		return nil
	case <-ctx.Done():
	}
	err := n.server.Close()
	<-drained
	return errors.Join(ctx.Err(), err)
}

func (n *Notice) serve(
	handler http.Handler,
) {
	n.server = &http.Server{Handler: handler, ReadHeaderTimeout: headerTimeout, ConnState: n.count}
	n.server.SetKeepAlivesEnabled(false)
	go func() { n.over <- n.server.Serve(n.listener) }()
}

func (n *Notice) count(
	_ net.Conn,
	state http.ConnState,
) {
	switch state {
	case http.StateNew:
		n.open.Add(1)
	case http.StateClosed, http.StateHijacked:
		n.open.Done()
	case http.StateActive, http.StateIdle:
	}
}
