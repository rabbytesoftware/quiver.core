package archive

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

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
	folder string
	half   int64

	mu     sync.Mutex
	latest map[Slot]*held
	left   []*held
}

func New(
	folder string,
	half int64,
) Archive {
	a := &archive{folder: folder, half: half, latest: make(map[Slot]*held)}
	a.sweep()
	return a
}

func (a *archive) Begin(
	slot Slot,
	run string,
) (Run, *os.File, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	folder := a.pathOf(slot)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return Run{}, nil, fmt.Errorf("archive: folder: %w", err)
	}
	rec, file, err := recording.Create(folder, run, a.half)
	if err != nil {
		return Run{}, nil, err
	}
	next := &held{Run: Run{Recording: rec, ID: run}}
	if err := nameLatest(folder, run); err != nil {
		_ = file.Close()
		a.leave(next)
		return Run{}, nil, err
	}

	before, hadOne := a.latest[slot]
	a.latest[slot] = next
	if hadOne {
		a.leave(before)
	}
	return next.Run, file, nil
}

func (a *archive) Hold(
	slot Slot,
) (Run, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()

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
	return nil
}

func (a *archive) recover(
	slot Slot,
	run string,
) error {
	rec, err := recording.Load(a.pathOf(slot), run, a.half)
	if errors.Is(err, recording.ErrNoFile) {
		return ErrNoRun
	}
	if err != nil {
		return err
	}
	a.latest[slot] = &held{Run: Run{Recording: rec, ID: run}}
	return nameLatest(a.pathOf(slot), run)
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
	found.Recording.Finish()
}

func (a *archive) Tick() (err error) {
	for _, run := range a.kept() {
		err = errors.Join(err, run.Tick())
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.discard()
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
