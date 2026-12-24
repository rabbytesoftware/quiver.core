package download

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func FetchAhead(
	ctx context.Context,
	req wizstep.Request,
	steps []domainstep.Step,
	report func(progress downloadjob.Progress),
) error {
	files := filesAhead(req, steps)
	if len(files) == 0 {
		return nil
	}
	if err := os.MkdirAll(req.Holding, holdingMode); err != nil {
		return fmt.Errorf("fetch ahead: holding folder: %w", err)
	}
	counted := newTally(files)
	for i, file := range files {
		if err := fetchFile(ctx, file, counted.reporting(i, report)); err != nil {
			return err
		}
	}
	return nil
}

func fetchFile(
	ctx context.Context,
	file aheadFile,
	report func(received int64, total *int64),
) error {
	err := holdFile(ctx, file, report)
	if err == nil {
		return nil
	}
	if file.required || ctx.Err() != nil {
		return &FetchError{URL: file.held.url, Err: err}
	}
	slog.WarnContext(ctx, "wizard: a file its step can do without was not fetched ahead", "url", file.held.url, "err", err)
	return nil
}

func holdFile(
	ctx context.Context,
	file aheadFile,
	report func(received int64, total *int64),
) error {
	size, isHeld, err := file.held.check(ctx)
	if err != nil {
		return err
	}
	if isHeld {
		report(size, &size)
		return file.held.promise(file.destinations)
	}
	if file.timeout > 0 {
		limited, cancel := context.WithTimeout(ctx, file.timeout)
		defer cancel()
		ctx = limited
	}
	if err := fns.Resume(ctx, file.held.url, file.held.partial(), report); err != nil {
		return err
	}
	if err := file.held.verifyPartial(ctx); err != nil {
		return err
	}
	return file.held.keep(file.destinations)
}
