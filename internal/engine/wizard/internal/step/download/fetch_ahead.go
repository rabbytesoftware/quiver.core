package download

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

const holdingMode = 0o750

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
		if err := file.fetch(ctx, counted.reporting(i, report)); err != nil {
			return err
		}
	}
	return nil
}

func (f aheadFile) fetch(
	ctx context.Context,
	report func(received int64, total *int64),
) error {
	err := f.hold(ctx, report)
	if err == nil {
		return nil
	}
	if f.required || ctx.Err() != nil {
		return &FetchError{URL: f.held.url, Err: err}
	}
	slog.WarnContext(ctx, "wizard: a file its step can do without was not fetched ahead", "url", f.held.url, "err", err)
	return nil
}

func (f aheadFile) hold(
	ctx context.Context,
	report func(received int64, total *int64),
) error {
	if size, whole := f.held.whole(); whole {
		report(size, &size)
		return nil
	}
	if f.timeout > 0 {
		limited, cancel := context.WithTimeout(ctx, f.timeout)
		defer cancel()
		ctx = limited
	}
	if err := fns.Resume(ctx, f.held.url, f.held.partial(), report); err != nil {
		return err
	}
	if err := f.verify(ctx); err != nil {
		return err
	}
	return f.held.keep()
}

func (f aheadFile) verify(
	ctx context.Context,
) error {
	if f.held.checksum == "" {
		return nil
	}
	err := verifyChecksum(ctx, f.held.partial(), f.held.checksum, f.held.url)
	if errors.Is(err, ErrChecksumMismatch) {
		f.held.discard()
	}
	return err
}
