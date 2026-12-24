package recording

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/filename"
)

const (
	currentSuffix = ".log"
	olderSuffix   = ".old"
	copySuffix    = ".tmp"
	labelSuffix   = ".json"
)

type Recording interface {
	Last(
		part Part,
	) (Kept, error)
	Read(
		from int64,
		limit int64,
	) ([]byte, int64, error)
	Position() int64
	Folder() string
	Changed() <-chan struct{}
	End() (int64, bool)
	Tick() error
	Finish()
	Resume()
	Writers() []domainRuntime.ProcessID
	NoteWriters(
		writers []domainRuntime.ProcessID,
	) error
	Move(
		folder string,
	) error
	Remove() error
}

type recording struct {
	run  string
	name string
	half int64

	mu       sync.RWMutex
	folder   string
	label    label
	oldest   int64
	olderEnd int64
	base     int64
	isCut    bool
	trouble  error

	isRemoved bool
	changed   chan struct{}
	finished  bool
	end       int64
}

func Create(
	folder string,
	run string,
	half int64,
) (Recording, *os.File, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, nil, fmt.Errorf("recording: folder: %w", err)
	}
	defer func() { _ = root.Close() }()

	r := newRecording(folder, run, half)
	file, err := root.OpenFile(r.name+currentSuffix, os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("recording: create: %w", err)
	}
	return r, file, nil
}

func Load(
	folder string,
	run string,
	half int64,
) (Recording, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, noFile(err)
	}
	defer func() { _ = root.Close() }()

	r := newRecording(folder, run, half)
	if _, err := root.Stat(r.name + currentSuffix); err != nil {
		return nil, noFile(err)
	}
	if err := r.settleCopy(root); err != nil {
		return nil, err
	}
	older, err := sizeOf(root, r.name+olderSuffix)
	if err != nil {
		return nil, err
	}
	r.base, r.olderEnd = older, older
	r.label = labelOf(root, r.name+labelSuffix)
	if err := r.leaveOutRepeated(root, older); err != nil {
		return nil, err
	}
	return r, nil
}

func newRecording(
	folder string,
	run string,
	half int64,
) *recording {
	return &recording{
		run:     run,
		name:    filename.Filename(run),
		half:    half,
		folder:  folder,
		changed: make(chan struct{}),
	}
}

func (r *recording) Position() int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.position()
}

func (r *recording) position() int64 {
	size, err := r.currentSize()
	if ignoreMissing(err) != nil {
		slog.Warn("recording: how much was printed is not known", "run", r.name, "err", err)
	}
	return r.base + size
}

func (r *recording) Folder() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.folder
}

func (r *recording) Changed() <-chan struct{} {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.changed
}

func (r *recording) End() (int64, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.end, r.finished
}

func (r *recording) Finish() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.finished {
		return
	}
	r.finished = true
	r.end = r.position()
	r.announce()
}

func (r *recording) Resume() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finished = false
}

func (r *recording) announce() {
	close(r.changed)
	r.changed = make(chan struct{})
}

func (r *recording) currentSize() (int64, error) {
	info, err := os.Stat(filepath.Join(r.folder, r.name+currentSuffix))
	if err != nil {
		return 0, noFile(err)
	}
	return info.Size(), nil
}
