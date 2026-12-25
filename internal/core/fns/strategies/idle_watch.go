package strategies

import (
	"context"
	"errors"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
)

var ErrStalled = errors.New("the server stopped sending")

type idleWatch struct {
	timer config.Timer
	limit time.Duration
	end   context.CancelCauseFunc
}

func watchIdle(
	ctx context.Context,
	limit time.Duration,
	after func(
		limit time.Duration,
		then func(),
	) config.Timer,
) (context.Context, *idleWatch) {
	watched, end := context.WithCancelCause(ctx)
	return watched, &idleWatch{
		timer: after(limit, func() { end(ErrStalled) }),
		limit: limit,
		end:   end,
	}
}

func (w *idleWatch) alive() {
	w.timer.Reset(w.limit)
}

func (w *idleWatch) stop() {
	w.timer.Stop()
	w.end(nil)
}
