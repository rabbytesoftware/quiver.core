package download

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func SizeAhead(
	ctx context.Context,
	req wizstep.Request,
	steps []domainstep.Step,
) (downloadjob.Size, error) {
	files := filesAhead(req, steps)
	counted := newTally(files)
	for i, file := range files {
		counted.totals[i] = file.size(ctx)
	}
	if err := ctx.Err(); err != nil {
		return downloadjob.Size{}, err
	}
	progress := counted.progress()
	return downloadjob.Size{Files: progress.Files, Held: progress.Received, Total: progress.Total}, nil
}

func (f aheadFile) size(
	ctx context.Context,
) *int64 {
	if size, whole := f.held.whole(); whole {
		return &size
	}
	size, err := fns.Size(ctx, f.held.url)
	if err != nil {
		slog.DebugContext(ctx, "wizard: ask the size of a file", "url", f.held.url, "err", err)
		return nil
	}
	return size
}
