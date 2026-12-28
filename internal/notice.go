package internal

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/starting"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

const isPreparing = "its data is being prepared"

type notice struct {
	given *starting.Notice
}

func giveNotice(
	cfg internalOpts,
) *notice {
	if cfg.listener == nil {
		return &notice{}
	}
	lent := cfg.listener.Lend()
	if cfg.scheme == remote {
		return &notice{given: starting.Give(lent, isPreparing)}
	}
	system := usecases.NewSystemUsecase(cfg.stop, cfg.startedBy)
	return &notice{given: starting.GiveLocal(lent, isPreparing, cfg.startedBy, system)}
}

func (n *notice) say(
	reason string,
) {
	if n.given == nil {
		return
	}
	n.given.Say(reason)
}

func (n *notice) end(
	ctx context.Context,
) {
	if n.given == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), apiDrainTimeout)
	defer cancel()
	if err := n.given.End(ctx); err != nil {
		slog.WarnContext(ctx, "internal: end the notice of a start", "err", err)
	}
}
