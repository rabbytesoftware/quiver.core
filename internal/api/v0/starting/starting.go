package starting

import (
	"context"
	"net"
	"sync/atomic"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/starting/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/starting/internal/server"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

type Notice interface {
	Say(
		reason string,
	)
	End(
		ctx context.Context,
	) error
}

type notice struct {
	reason atomic.Value
	server server.Server
}

func Unheard() Notice {
	return newNotice("")
}

func Give(
	listener net.Listener,
	reason string,
) Notice {
	n := newNotice(reason)
	n.server = server.Serve(listener, router.New(n.said))
	return n
}

func GiveLocal(
	listener net.Listener,
	reason string,
	startedBy string,
	system usecases.SystemUsecase,
) Notice {
	n := newNotice(reason)
	n.server = server.Serve(listener, router.NewLocal(n.said, startedBy, system))
	return n
}

func newNotice(
	reason string,
) *notice {
	n := &notice{}
	n.Say(reason)
	return n
}

func (n *notice) Say(
	reason string,
) {
	n.reason.Store(reason)
}

func (n *notice) End(
	ctx context.Context,
) error {
	if n.server == nil {
		return nil
	}
	return n.server.End(ctx)
}

func (n *notice) said() string {
	return n.reason.Load().(string)
}
