package strategies

import (
	"context"
	"errors"
	"time"
)

var ErrStalled = errors.New("the server stopped sending")

type idleWatch struct {
	timer *time.Timer
	limit time.Duration
	end   context.CancelCauseFunc
}

func watchIdle(
	ctx context.Context,
	limit time.Duration,
) (context.Context, *idleWatch) {
	watched, end := context.WithCancelCause(ctx)
	return watched, &idleWatch{
		timer: time.AfterFunc(limit, func() { end(ErrStalled) }),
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
