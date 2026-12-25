package recording

import (
	"errors"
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
	Tick() (hasTrimmed bool, err error)
	Finish()
	Resume()
	Writers() []domainRuntime.ProcessID
	NoteWriters(
		writers []domainRuntime.ProcessID,
		isRunning func(
			process domainRuntime.ProcessID,
		) bool,
	) error
	Move(
		folder string,
	) error
	RemoveUnwritten(
		isRunning func(
			process domainRuntime.ProcessID,
		) bool,
	) (isGone bool, err error)
}

type recording struct {
	run  string
	name string
	half int64

	link func(
		from string,
		to string,
	) error
	rename func(
		from string,
		to string,
	) error

	work sync.Mutex

	mu        sync.Mutex
	folder    string
	label     label
	older     string
	strays    []string
	count     int64
	oldest    int64
	olderEnd  int64
	base      int64
	seen      int64
	hasFailed bool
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
	if err := r.findOlder(root); err != nil {
		return nil, err
	}
	r.label = labelOf(root, r.name+labelSuffix)
	if err := errors.Join(r.settle(root), removeIfPresent(root, r.name+copySuffix)); err != nil {
		slog.Warn("recording: what a trim left can't be put in order yet", "run", run, "err", err)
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
		link:    os.Link,
		rename:  os.Rename,
		folder:  folder,
		changed: make(chan struct{}),
	}
}

func (r *recording) Position() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.position()
}

func (r *recording) position() int64 {
	v, err := r.look()
	if ignoreMissing(err) != nil {
		slog.Warn("recording: how much was printed is not known", "run", r.name, "err", err)
	}
	if err != nil {
		return r.base
	}
	return v.positionOf(v.end)
}

func (r *recording) Folder() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.folder
}

func (r *recording) Changed() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changed
}

func (r *recording) End() (int64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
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

func (r *recording) wake() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.announce()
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
	if !info.Mode().IsRegular() {
		return 0, errNotAFile
	}
	return info.Size(), nil
}
