package appwatch

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type AppWatch interface {
	WatchApps(
		ctx context.Context,
	)
	StopWatchingApps(
		ctx context.Context,
	)
	LookForApps(
		ctx context.Context,
	)
}

type appWatch struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	detector  detector
	folders   folders
	arrows    func(
		ctx context.Context,
	) ([]models.ArrowView, error)
	os       domain.OS
	ticks    Ticks
	watching shutdown.Group
	once     sync.Once

	mu      sync.Mutex
	leaving map[domain.Namespace]domainRuntime.Process
}

func New(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	detector detector,
	folders folders,
	arrows func(
		ctx context.Context,
	) ([]models.ArrowView, error),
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
		watching:  shutdown.NewGroup(),
	}
}

func (w *appWatch) WatchApps(
	ctx context.Context,
) {
	if w.ticks == nil {
		return
	}
	w.once.Do(func() { w.watching.Go(ctx, w.run) })
}

func (w *appWatch) StopWatchingApps(
	ctx context.Context,
) {
	if err := w.watching.Stop(ctx); err != nil {
		slog.WarnContext(ctx, "app watch: still looking", "err", err)
	}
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
