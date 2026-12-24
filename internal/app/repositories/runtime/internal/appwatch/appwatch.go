package appwatch

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type AppWatch interface {
	WatchApps(
		ctx context.Context,
	)
	StopWatchingApps()
	LookForApps(
		ctx context.Context,
	)
}

type appWatch struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	detector  detector
	folders   folders
	arrows    func(ctx context.Context) ([]models.ArrowView, error)
	os        domain.OS
	ticks     Ticks
	cancel    context.CancelFunc
	done      chan struct{}

	mu      sync.Mutex
	leaving map[domain.Namespace]domainRuntime.Process
}

func New(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	detector detector,
	folders folders,
	arrows func(ctx context.Context) ([]models.ArrowView, error),
	os domain.OS,
	ticks Ticks,
) AppWatch {
	return &appWatch{
		axRuntime: axRuntime,
		detector:  detector,
		folders:   folders,
		arrows:    arrows,
		os:        os,
		ticks:     ticks,
	}
}

func (w *appWatch) WatchApps(
	ctx context.Context,
) {
	if w.ticks == nil || w.cancel != nil {
		return
	}
	ctx, w.cancel = context.WithCancel(ctx)
	w.done = make(chan struct{})
	go w.run(ctx)
}

func (w *appWatch) StopWatchingApps() {
	if w.cancel == nil {
		return
	}
	w.cancel()
	<-w.done
}

func (w *appWatch) LookForApps(
	ctx context.Context,
) {
	if w.ticks == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()

	views, err := w.arrows(ctx)
	if err != nil {
		slog.WarnContext(ctx, "app watch: list arrows", "err", err)
		return
	}
	p := newPass(w, w.leaving)
	p.collect(ctx, views)
	p.adopt(ctx)
	w.leaving = p.leaving
}

func (w *appWatch) run(
	ctx context.Context,
) {
	defer close(w.done)
	ticks, stop := w.ticks()
	defer stop()

	w.LookForApps(ctx)
	for ticked(ctx, ticks) {
		w.LookForApps(ctx)
	}
}

func ticked(
	ctx context.Context,
	ticks <-chan time.Time,
) bool {
	select {
	case <-ctx.Done():
		return false
	case <-ticks:
		return ctx.Err() == nil
	}
}
