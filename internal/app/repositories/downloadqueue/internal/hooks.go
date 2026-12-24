package downloadqueueinternal

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/bind"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const everyChange = "download.*.*"

type Hooks interface {
	OnChanged(
		react func(ctx context.Context, queue downloadjob.Queue),
	) error
	OnProgress(
		react func(ctx context.Context, id string, progress downloadjob.Progress),
	) error
	Resized(
		ctx context.Context,
	)
	Progressed(
		ctx context.Context,
		id string,
		progress downloadjob.Progress,
	)
}

type hooks struct {
	ax         asynx.Asynx[downloadjob.Queue]
	read       func(ctx context.Context) (downloadjob.Queue, error)
	mu         sync.Mutex
	changed    []func(ctx context.Context, queue downloadjob.Queue)
	progressed []func(ctx context.Context, id string, progress downloadjob.Progress)
}

func NewHooks(
	ax asynx.Asynx[downloadjob.Queue],
	read func(ctx context.Context) (downloadjob.Queue, error),
) Hooks {
	return &hooks{ax: ax, read: read}
}

func (h *hooks) OnChanged(
	react func(ctx context.Context, queue downloadjob.Queue),
) error {
	h.mu.Lock()
	h.changed = append(h.changed, react)
	h.mu.Unlock()
	return bind.OnEvent(h.ax, asynx.Topic(everyChange), func(
		ctx context.Context,
		_ asynxModels.Event[downloadjob.Queue],
	) error {
		return h.announce(ctx, react)
	})
}

func (h *hooks) OnProgress(
	react func(ctx context.Context, id string, progress downloadjob.Progress),
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.progressed = append(h.progressed, react)
	return nil
}

func (h *hooks) Resized(
	ctx context.Context,
) {
	h.mu.Lock()
	reactions := h.changed
	h.mu.Unlock()
	if err := h.announce(ctx, reactions...); err != nil {
		slog.WarnContext(ctx, "download queue: tell the new size of a job", "err", err)
	}
}

func (h *hooks) announce(
	ctx context.Context,
	reactions ...func(ctx context.Context, queue downloadjob.Queue),
) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	queue, err := h.read(ctx)
	if err != nil {
		return fmt.Errorf("download queue: read what changed: %w", err)
	}
	for _, react := range reactions {
		react(ctx, queue)
	}
	return nil
}

func (h *hooks) Progressed(
	ctx context.Context,
	id string,
	progress downloadjob.Progress,
) {
	h.mu.Lock()
	defer h.mu.Unlock()
	queue, err := h.read(ctx)
	if err != nil {
		slog.WarnContext(ctx, "download queue: tell the progress of a job", "job", id, "err", err)
		return
	}
	job, _ := queue.Find(id)
	if queue.Paused || job.Stage != downloadjob.StageDownloading {
		return
	}
	for _, react := range h.progressed {
		react(ctx, id, progress)
	}
}
