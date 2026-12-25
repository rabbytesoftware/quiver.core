package archive

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

type Archive interface {
	Begin(
		slot Slot,
		run string,
	) (Run, *os.File, error)
	Hold(
		slot Slot,
	) (Run, func(), error)
	Resume(
		slot Slot,
		run string,
	) error
	Finish(
		slot Slot,
		run string,
	)
	NoteWriters(
		slot Slot,
		run string,
		writers []domainRuntime.ProcessID,
	) error
	Rename(
		from string,
		to string,
	) error
	Remove(
		owner string,
	) error
	Tick() error
}

type archive struct {
	folder    string
	half      int64
	isRunning func(
		process domainRuntime.ProcessID,
	) bool

	mu     sync.Mutex
	latest map[Slot]*held
	lost   map[Slot]*LostError
	left   []*held
}

func New(
	folder string,
	half int64,
	isRunning func(
		process domainRuntime.ProcessID,
	) bool,
) Archive {
	a := &archive{
		folder:    folder,
		half:      half,
		isRunning: isRunning,
		latest:    make(map[Slot]*held),
		lost:      make(map[Slot]*LostError),
	}
	a.sweep()
	a.dropHalfMoved()
	return a
}

func (a *archive) Begin(
	slot Slot,
	run string,
) (Run, *os.File, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	next, file, err := a.create(slot, run)
	if err != nil {
		return Run{}, nil, errors.Join(err, a.lose(slot, run, err))
	}
	before, hadOne := a.latest[slot]
	a.latest[slot] = next
	delete(a.lost, slot)
	if hadOne {
		a.leave(before)
	}
	return next.Run, file, nil
}

func (a *archive) create(
	slot Slot,
	run string,
) (*held, *os.File, error) {
	folder := a.pathOf(slot)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, nil, fmt.Errorf("archive: folder: %w", err)
	}
	rec, file, err := recording.Create(folder, run, a.half)
	if err != nil {
		return nil, nil, err
	}
	next := &held{Run: Run{Recording: rec, ID: run}}
	if err := nameLatest(folder, run); err != nil {
		_ = file.Close()
		a.leave(next)
		return nil, nil, err
	}
	return next, file, nil
}

func (a *archive) Hold(
	slot Slot,
) (Run, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if lost, ok := a.lost[slot]; ok {
		return Run{}, nil, lost
	}
	found, ok := a.latest[slot]
	if !ok {
		return Run{}, nil, ErrNoRun
	}
	found.readers++
	return found.Run, func() { a.release(found) }, nil
}

func (a *archive) release(
	run *held,
) {
	a.mu.Lock()
	defer a.mu.Unlock()
	run.readers--
	a.discard()
}

func (a *archive) Resume(
	slot Slot,
	run string,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	found, ok := a.latest[slot]
	if !ok {
		return a.recover(slot, run)
	}
	if found.ID != run {
		return ErrNoRun
	}
	found.Resume()
	return name(found)
}

func (a *archive) recover(
	slot Slot,
	run string,
) error {
	found, err := a.takeBack(slot, run)
	if errors.Is(err, recording.ErrNoFile) {
		return ErrNoRun
	}
	if err != nil {
		return err
	}
	found.isUnnamed = true
	a.latest[slot] = found
	delete(a.lost, slot)
	return name(found)
}

func (a *archive) takeBack(
	slot Slot,
	run string,
) (*held, error) {
	folder := a.pathOf(slot)
	at := slices.IndexFunc(a.left, func(
		left *held,
	) bool {
		return left.ID == run && left.Folder() == folder
	})
	if at < 0 {
		return load(folder, run, a.half)
	}
	found := a.left[at]
	a.left = slices.Delete(a.left, at, at+1)
	found.Resume()
	return found, nil
}

func (a *archive) Finish(
	slot Slot,
	run string,
) {
	a.mu.Lock()
	defer a.mu.Unlock()

	found, ok := a.latest[slot]
	if !ok || found.ID != run {
		return
	}
	found.Finish()
}

func (a *archive) Tick() (err error) {
	runs := a.kept()
	done := make([]outcome, 0, len(runs))
	for _, run := range runs {
		hasTrimmed, err := run.Tick()
		done = append(done, outcome{hasWorked: hasTrimmed, err: err})
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.discard()
	for at, run := range runs {
		err = errors.Join(err, run.unsaid(done[at].and(nameAgain(run))))
	}
	return err
}

func (a *archive) kept() []*held {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.AppendSeq(slices.Clone(a.left), maps.Values(a.latest))
}

func (a *archive) pathOf(
	slot Slot,
) string {
	return filepath.Join(a.folder, slot.folder())
}
