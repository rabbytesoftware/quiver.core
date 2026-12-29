package sighting

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

func UseIn(
	rt runtime.Runtime,
) workfs.InUse {
	return func(
		ctx context.Context,
		folder string,
	) bool {
		return isUsed(ctx, rt, folder)
	}
}

func isUsed(
	ctx context.Context,
	rt runtime.Runtime,
	folder string,
) bool {
	running, err := rt.Running(ctx)
	if err != nil {
		slog.WarnContext(ctx, "wizard: whether a program still runs can't be read, its files stay", "path", folder, "err", err)
		return true
	}
	return len(Inside(running, []string{folder})) > 0
}
