package transcript

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/reading"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

type Transcript interface {
	Open(
		ctx context.Context,
		key Key,
	) (*os.File, error)
	Tail(
		ctx context.Context,
		key Key,
		lines int,
	) (Excerpt, error)
	Follow(
		ctx context.Context,
		key Key,
		lines int,
	) (<-chan string, error)
	Watch(
		ctx context.Context,
		key Key,
	) error
	Close(
		ctx context.Context,
		key Key,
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
	folder string
	half   int64

	mu         sync.Mutex
	recordings map[Key]recording.Recording

	stopped context.Context
	stop    context.CancelFunc
	working sync.WaitGroup
}

func New(
	folder string,
	limit int64,
	ticks <-chan time.Time,
) Transcript {
	t := &transcript{
		folder:     folder,
		half:       max(limit/2, 1),
		recordings: make(map[Key]recording.Recording),
	}
	t.stopped, t.stop = context.WithCancel(context.Background())
	t.working.Go(func() {
		t.keepLimit(ticks)
	})
	return t
}

func (t *transcript) Open(
	_ context.Context,
	key Key,
) (*os.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.finish(key.slot())
	rec, file, err := recording.Create(t.ownerFolder(key.Owner), key.Method, key.Run, t.half)
	if err != nil {
		return nil, fmt.Errorf("transcript: open: %w", err)
	}
	t.recordings[key.slot()] = rec
	return file, nil
}

func (t *transcript) Tail(
	_ context.Context,
	key Key,
	lines int,
) (Excerpt, error) {
	rec, err := t.find(key)
	if err != nil {
		return Excerpt{}, fmt.Errorf("transcript: tail: %w", err)
	}

	kept, err := rec.Kept()
	if err != nil {
		return Excerpt{}, fmt.Errorf("transcript: tail: %w", err)
	}
	return Excerpt{Run: kept.Run, Text: string(kept.Text), Truncated: kept.Dropped}.Last(lines), nil
}

func (t *transcript) Follow(
	ctx context.Context,
	key Key,
	lines int,
) (<-chan string, error) {
	rec, err := t.find(key)
	if err != nil {
		return nil, fmt.Errorf("transcript: follow: %w", err)
	}

	kept, err := rec.Kept()
	if err != nil {
		return nil, fmt.Errorf("transcript: follow: %w", err)
	}
	if key.Run != "" && key.Run != kept.Run {
		return nil, fmt.Errorf("transcript: follow: %w", ErrNotRecorded)
	}
	first := Excerpt{Text: string(kept.Text)}.Last(lines)
	return t.follow(ctx, rec, first.Text, kept.Next), nil
}

func (t *transcript) follow(
	ctx context.Context,
	rec recording.Recording,
	first string,
	next int64,
) <-chan string {
	t.mu.Lock()
	defer t.mu.Unlock()
	parts := make(chan string)
	if t.stopped.Err() != nil {
		close(parts)
		return parts
	}

	ctx, cancel := context.WithCancel(ctx)
	release := context.AfterFunc(t.stopped, cancel)
	t.working.Go(func() {
		defer cancel()
		defer release()
		reading.Follow(ctx, rec, []byte(first), next, parts)
	})
	return parts
}

func (t *transcript) Watch(
	_ context.Context,
	key Key,
) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	rec, err := t.load(key)
	if err != nil {
		return fmt.Errorf("transcript: watch: %w", err)
	}
	if rec.Run() != key.Run {
		return fmt.Errorf("transcript: watch: %w", ErrNotRecorded)
	}
	t.finish(key.slot())
	t.recordings[key.slot()] = rec
	return nil
}

func (t *transcript) Close(
	_ context.Context,
	key Key,
) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.finish(key)
	return nil
}

func (t *transcript) Rename(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	old := t.ownerFolder(from)
	if _, err := os.Stat(old); errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	t.forget(from)
	t.forget(to)
	if err := os.RemoveAll(t.ownerFolder(to)); err != nil {
		return fmt.Errorf("transcript: rename: %w", err)
	}
	if err := os.Rename(old, t.ownerFolder(to)); err != nil {
		return fmt.Errorf("transcript: rename: %w", err)
	}
	return nil
}

func (t *transcript) Remove(
	_ context.Context,
	owner domain.Namespace,
) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.forget(owner)
	if err := os.RemoveAll(t.ownerFolder(owner)); err != nil {
		return fmt.Errorf("transcript: remove: %w", err)
	}
	return nil
}

func (t *transcript) Shutdown(
	ctx context.Context,
) error {
	t.mu.Lock()
	t.stop()
	t.mu.Unlock()

	done := make(chan struct{})
	go func() {
		t.working.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("transcript: shutdown: %w", ctx.Err())
	}
}

func (t *transcript) keepLimit(
	ticks <-chan time.Time,
) {
	for t.awaitTick(ticks) {
		t.tick()
	}
}

func (t *transcript) awaitTick(
	ticks <-chan time.Time,
) bool {
	select {
	case <-t.stopped.Done():
		return false
	case <-ticks:
		return true
	}
}

func (t *transcript) tick() {
	for _, rec := range t.all() {
		warn(rec.Tick())
	}
}

func warn(
	err error,
) {
	if err != nil {
		slog.Warn("transcript: keeping the limit failed", "err", err)
	}
}

func (t *transcript) all() []recording.Recording {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Collect(maps.Values(t.recordings))
}

func (t *transcript) find(
	key Key,
) (recording.Recording, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if rec, ok := t.recordings[key.slot()]; ok {
		return rec, nil
	}
	rec, err := t.load(key)
	if err != nil {
		return nil, err
	}
	rec.Finish()
	return rec, nil
}

func (t *transcript) load(
	key Key,
) (recording.Recording, error) {
	rec, err := recording.Load(t.ownerFolder(key.Owner), key.Method, t.half)
	if errors.Is(err, recording.ErrNoFile) {
		return nil, ErrNotRecorded
	}
	return rec, err
}

func (t *transcript) finish(
	key Key,
) {
	rec, ok := t.recordings[key.slot()]
	if ok && (key.Run == "" || key.Run == rec.Run()) {
		rec.Finish()
	}
}

func (t *transcript) forget(
	owner domain.Namespace,
) {
	for key, rec := range t.recordings {
		t.release(key, rec, owner)
	}
}

func (t *transcript) release(
	key Key,
	rec recording.Recording,
	owner domain.Namespace,
) {
	if key.Owner != owner {
		return
	}
	rec.Finish()
	delete(t.recordings, key)
}

func (t *transcript) ownerFolder(
	owner domain.Namespace,
) string {
	return filepath.Join(t.folder, recording.Filename(owner.String()))
}
