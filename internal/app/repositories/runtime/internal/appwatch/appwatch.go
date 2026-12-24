package appwatch

import (
	"context"
	"log/slog"
	"maps"
	"sync"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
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
	LeaveApps(
		ctx context.Context,
		names ...domain.Namespace,
	) (letBack func())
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

	mu   sync.Mutex
	left map[domain.Namespace]int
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
		left:      map[domain.Namespace]int{},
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
	w.mu.Lock()
	defer w.mu.Unlock()
	w.look(ctx)
}

func (w *appWatch) LeaveApps(
	ctx context.Context,
	names ...domain.Namespace,
) (letBack func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.look(ctx)
	for _, ns := range names {
		w.left[ns]++
	}
	return sync.OnceFunc(func() { w.letBack(names) })
}

func (w *appWatch) letBack(
	names []domain.Namespace,
) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, ns := range names {
		w.left[ns]--
	}
	maps.DeleteFunc(w.left, func(_ domain.Namespace, times int) bool { return times == 0 })
}

func (w *appWatch) look(
	ctx context.Context,
) {
	if w.ticks == nil {
		return
	}
	views, err := w.arrows(ctx)
	if err != nil {
		slog.WarnContext(ctx, "app watch: list arrows", "err", err)
		return
	}
	p := newPass(w)
	p.collect(ctx, views)
	p.adopt(ctx)
}

func (w *appWatch) run(
	ctx context.Context,
) {
	ticks, stop := w.ticks()
	defer stop()

	w.LookForApps(ctx)
	for tick.Await(ctx, ticks) {
		w.LookForApps(ctx)
	}
}
