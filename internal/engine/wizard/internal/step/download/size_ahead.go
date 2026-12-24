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
		counted.totals[i] = sizeOf(ctx, file.held)
	}
	if err := ctx.Err(); err != nil {
		return downloadjob.Size{}, err
	}
	progress := counted.progress()
	return downloadjob.Size{Files: progress.Files, Held: progress.Received, Total: progress.Total}, nil
}

func sizeOf(
	ctx context.Context,
	held heldFile,
) *int64 {
	if size, whole := held.whole(); whole {
		return &size
	}
	size, err := fns.Size(ctx, held.url)
	if err != nil {
		slog.DebugContext(ctx, "wizard: ask the size of a file", "url", held.url, "err", err)
		return nil
	}
	return size
}
