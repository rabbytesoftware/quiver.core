package recording

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

const (
	currentSuffix = ".log"
	olderSuffix   = ".old"
	copySuffix    = ".tmp"
	labelSuffix   = ".json"
)

type Recording interface {
	Run() string
	Kept() (Kept, error)
	Read(
		from int64,
		limit int64,
	) ([]byte, int64, error)
	Changed() <-chan struct{}
	End() (int64, bool)
	Tick() error
	Finish()
}

type recording struct {
	folder string
	name   string
	half   int64

	mu       sync.RWMutex
	label    label
	oldest   int64
	base     int64
	changed  chan struct{}
	finished bool
	end      int64
}

func Create(
	folder string,
	method string,
	run string,
	half int64,
) (Recording, *os.File, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, nil, fmt.Errorf("recording: folder: %w", err)
	}

	r := newRecording(folder, method, half)
	r.label = label{Run: run}

	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, nil, fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()

	file, err := r.create(root)
	if err != nil {
		return nil, nil, err
	}
	return r, file, nil
}

func Load(
	folder string,
	method string,
	half int64,
) (Recording, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, noFile(err)
	}
	defer func() { _ = root.Close() }()

	r := newRecording(folder, method, half)
	if _, err := root.Stat(r.name + currentSuffix); err != nil {
		return nil, noFile(err)
	}

	older, err := sizeOf(root, r.name+olderSuffix)
	if err != nil {
		return nil, err
	}
	r.oldest = -older

	r.label, err = readLabel(root, r.name+labelSuffix)
	if err != nil {
		return nil, noFile(err)
	}
	return r, nil
}

func newRecording(
	folder string,
	method string,
	half int64,
) *recording {
	return &recording{
		folder:  folder,
		name:    Filename(method),
		half:    half,
		changed: make(chan struct{}),
	}
}

func (r *recording) create(
	root *os.Root,
) (*os.File, error) {
	if err := errors.Join(
		removeIfPresent(root, r.name+currentSuffix),
		removeIfPresent(root, r.name+olderSuffix),
		removeIfPresent(root, r.name+labelSuffix),
	); err != nil {
		return nil, err
	}

	if err := r.label.write(root, r.name+labelSuffix); err != nil {
		return nil, err
	}

	file, err := root.OpenFile(r.name+currentSuffix, os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("recording: create: %w", err)
	}
	return file, nil
}

func (r *recording) Run() string {
	return r.label.Run
}

func (r *recording) Kept() (Kept, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	older, err := r.readHalf(olderSuffix, 0, r.base-r.oldest)
	if err != nil {
		return Kept{}, err
	}
	size, err := r.currentSize()
	if err != nil {
		return Kept{}, err
	}
	current, err := r.readHalf(currentSuffix, 0, size)
	if err != nil {
		return Kept{}, err
	}
	return Kept{
		Run:     r.label.Run,
		Text:    append(older, current...),
		Next:    r.base + int64(len(current)),
		Dropped: r.label.Dropped,
	}, nil
}

func (r *recording) Read(
	from int64,
	limit int64,
) ([]byte, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	from = max(from, r.oldest)
	if from < r.base {
		text, err := r.readHalf(olderSuffix, from-r.oldest, min(limit, r.base-from))
		return text, from, err
	}
	text, err := r.readHalf(currentSuffix, from-r.base, limit)
	return text, from, err
}

func (r *recording) Tick() error {
	defer r.announce()
	return r.trim()
}

func (r *recording) trim() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	size, err := r.currentSize()
	if err != nil || size <= r.half {
		return ignoreMissing(err)
	}

	root, err := os.OpenRoot(r.folder)
	if err != nil {
		return fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()

	copied, copyErr := r.replaceOlder(root, size)
	if err := empty(root, r.name+currentSuffix); err != nil {
		return errors.Join(copyErr, err)
	}

	dropped := r.oldest < r.base || copied < size
	r.base += size
	r.oldest = r.base - copied
	return errors.Join(copyErr, r.noteDropped(root, dropped))
}

func (r *recording) noteDropped(
	root *os.Root,
	dropped bool,
) error {
	if !dropped || r.label.Dropped {
		return nil
	}
	r.label.Dropped = true
	return r.label.write(root, r.name+labelSuffix)
}

func (r *recording) replaceOlder(
	root *os.Root,
	size int64,
) (int64, error) {
	copied, err := copyEnd(root, r.name+currentSuffix, r.name+copySuffix, size, min(size, r.half))
	if err == nil {
		err = root.Rename(r.name+copySuffix, r.name+olderSuffix)
	}
	if err != nil {
		return 0, errors.Join(
			fmt.Errorf("recording: older half: %w", err),
			removeIfPresent(root, r.name+copySuffix),
			removeIfPresent(root, r.name+olderSuffix),
		)
	}
	return copied, nil
}

func (r *recording) Changed() <-chan struct{} {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.changed
}

func (r *recording) announce() {
	r.mu.Lock()
	defer r.mu.Unlock()
	close(r.changed)
	r.changed = make(chan struct{})
}

func (r *recording) Finish() {
	r.finish()
	r.announce()
}

func (r *recording) finish() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.finished {
		return
	}
	size, err := r.currentSize()
	if ignoreMissing(err) != nil {
		slog.Warn("recording: the end of the run is not known", "method", r.name, "err", err)
	}
	r.finished = true
	r.end = r.base + size
}

func (r *recording) End() (int64, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.end, r.finished
}

func (r *recording) currentSize() (int64, error) {
	info, err := os.Stat(filepath.Join(r.folder, r.name+currentSuffix))
	if err != nil {
		return 0, fmt.Errorf("recording: size: %w", err)
	}
	return info.Size(), nil
}

func (r *recording) readHalf(
	suffix string,
	offset int64,
	length int64,
) ([]byte, error) {
	if length <= 0 {
		return nil, nil
	}

	file, err := os.OpenInRoot(r.folder, r.name+suffix)
	if err != nil {
		return nil, fmt.Errorf("recording: read: %w", err)
	}
	defer func() { _ = file.Close() }()

	text, err := io.ReadAll(io.NewSectionReader(file, offset, length))
	if err != nil {
		return nil, fmt.Errorf("recording: read: %w", err)
	}
	return text, nil
}
