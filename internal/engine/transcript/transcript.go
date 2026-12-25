package transcript

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/archive"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/reading"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

type Transcript interface {
	Open(
		ctx context.Context,
		key Key,
	) (Sheet, error)
	Tail(
		ctx context.Context,
		key Key,
		lines int,
	) (Excerpt, error)
	Excerpt(
		ctx context.Context,
		key Key,
		part Part,
	) (Excerpt, error)
	Follow(
		ctx context.Context,
		key Key,
		lines int,
	) (Feed, error)
	Resume(
		ctx context.Context,
		key Key,
	) error
	Close(
		ctx context.Context,
		key Key,
	)
	NoteWriters(
		ctx context.Context,
		key Key,
		writers []domainRuntime.ProcessID,
	) error
	Rename(
		ctx context.Context,
		from domain.Namespace,
		to domain.Namespace,
	) error
	Remove(
		ctx context.Context,
		owner domain.Namespace,
	) error
	Shutdown(
		ctx context.Context,
	) error
}

type transcript struct {
	limit   int64
	archive archive.Archive
	work    shutdown.Group
}

func New(
	folder string,
	limit int64,
	ticks <-chan time.Time,
	isRunning func(
		process domainRuntime.ProcessID,
	) bool,
) Transcript {
	half := max(limit/2, 1)
	t := &transcript{
		limit:   2 * half,
		archive: archive.New(folder, half, isRunning),
		work:    shutdown.NewGroup(),
	}
	t.work.Go(context.Background(), func(ctx context.Context) { t.keepLimit(ctx, ticks) })
	return t
}

func (t *transcript) Open(
	_ context.Context,
	key Key,
) (Sheet, error) {
	run, file, err := t.archive.Begin(key.slot(), key.Run)
	if err != nil {
		return Sheet{}, fmt.Errorf("transcript: open: %w", err)
	}
	return Sheet{File: file, Position: run.Position}, nil
}

func (t *transcript) Tail(
	ctx context.Context,
	key Key,
	lines int,
) (Excerpt, error) {
	return t.Excerpt(ctx, key, t.tail(lines))
}

func (t *transcript) Excerpt(
	_ context.Context,
	key Key,
	part Part,
) (Excerpt, error) {
	run, release, err := t.hold(key)
	if err != nil {
		return Excerpt{}, fmt.Errorf("transcript: excerpt: %w", err)
	}
	defer release()

	_, isOver := run.End()
	kept, err := run.Last(part)
	if err != nil {
		return Excerpt{}, fmt.Errorf("transcript: excerpt: %w", notRecorded(err))
	}
	return Excerpt{Run: run.ID, Text: string(kept.Text), Truncated: kept.Truncated, Running: !isOver}, nil
}

func (t *transcript) Follow(
	ctx context.Context,
	key Key,
	lines int,
) (Feed, error) {
	run, release, err := t.hold(key)
	if err != nil {
		return nil, fmt.Errorf("transcript: follow: %w", err)
	}

	kept, err := run.Last(t.tail(lines))
	if err != nil {
		release()
		return nil, fmt.Errorf("transcript: follow: %w", notRecorded(err))
	}
	return t.follow(ctx, run, kept, release), nil
}

func (t *transcript) follow(
	ctx context.Context,
	run archive.Run,
	kept recording.Kept,
	release func(),
) Feed {
	f := &feed{run: run.ID, parts: make(chan string)}
	started := t.work.Go(ctx, func(
		ctx context.Context,
	) {
		err := reading.Follow(ctx, run, kept.Text, kept.Next, f.parts)
		release()
		f.end(err)
	})
	if !started {
		release()
		f.end(ErrStopped)
	}
	return f
}

func (t *transcript) Resume(
	_ context.Context,
	key Key,
) error {
	if err := t.archive.Resume(key.slot(), key.Run); err != nil {
		return fmt.Errorf("transcript: resume: %w", notRecorded(err))
	}
	return nil
}

func (t *transcript) Close(
	_ context.Context,
	key Key,
) {
	t.archive.Finish(key.slot(), key.Run)
}

func (t *transcript) NoteWriters(
	_ context.Context,
	key Key,
	writers []domainRuntime.ProcessID,
) error {
	if err := t.archive.NoteWriters(key.slot(), key.Run, writers); err != nil {
		return fmt.Errorf("transcript: note who prints: %w", notRecorded(err))
	}
	return nil
}

func (t *transcript) Rename(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	if err := t.archive.Rename(from.String(), to.String()); err != nil {
		return fmt.Errorf("transcript: rename: %w", err)
	}
	return nil
}

func (t *transcript) Remove(
	_ context.Context,
	owner domain.Namespace,
) error {
	if err := t.archive.Remove(owner.String()); err != nil {
		return fmt.Errorf("transcript: remove: %w", err)
	}
	return nil
}

func (t *transcript) Shutdown(
	ctx context.Context,
) error {
	if err := t.work.Stop(ctx); err != nil {
		return fmt.Errorf("transcript: shutdown: %w", err)
	}
	return nil
}

func (t *transcript) keepLimit(
	ctx context.Context,
	ticks <-chan time.Time,
) {
	for tick.Await(ctx, ticks) {
		t.cutToLimit(ctx)
	}
}

func (t *transcript) cutToLimit(
	ctx context.Context,
) {
	if err := t.archive.Tick(); err != nil {
		slog.WarnContext(ctx, "transcript: keeping the limit failed", "err", err)
	}
}

func (t *transcript) tail(
	lines int,
) Part {
	return Part{To: math.MaxInt64, Lines: lines, Bytes: t.limit}
}

func (t *transcript) hold(
	key Key,
) (archive.Run, func(), error) {
	run, release, err := t.archive.Hold(key.slot())
	if err != nil {
		return archive.Run{}, nil, notRecorded(err)
	}
	if key.Run != "" && key.Run != run.ID {
		release()
		return archive.Run{}, nil, ErrNotRecorded
	}
	return run, release, nil
}

func notRecorded(
	err error,
) error {
	if errors.Is(err, archive.ErrNoRun) || errors.Is(err, recording.ErrNoFile) {
		return fmt.Errorf("%w: %w", ErrNotRecorded, err)
	}
	return err
}
