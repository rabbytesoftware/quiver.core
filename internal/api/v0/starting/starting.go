package starting

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

const headerTimeout = 30 * time.Second

type Notice struct {
	server *http.Server
	over   chan error
}

func Give(
	listener net.Listener,
	reason string,
) *Notice {
	return serve(listener, newRouter(reason))
}

func GiveLocal(
	listener net.Listener,
	reason string,
	system usecases.SystemUsecase,
) *Notice {
	router := newRouter(reason)
	addShutdown(router, system)
	return serve(listener, router)
}

func (n *Notice) End(
	ctx context.Context,
) error {
	err := n.server.Shutdown(ctx)
	if err != nil {
		err = errors.Join(err, n.server.Close())
	}
	if served := <-n.over; !errors.Is(served, http.ErrServerClosed) {
		err = errors.Join(err, served)
	}
	return err
}

func serve(
	listener net.Listener,
	handler http.Handler,
) *Notice {
	notice := &Notice{
		server: &http.Server{Handler: handler, ReadHeaderTimeout: headerTimeout},
		over:   make(chan error, 1),
	}
	notice.server.SetKeepAlivesEnabled(false)
	go func() { notice.over <- notice.server.Serve(listener) }()
	return notice
}
