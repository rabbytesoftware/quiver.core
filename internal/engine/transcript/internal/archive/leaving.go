package archive

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/filename"
)

func (a *archive) Remove(
	owner string,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.remove(filename.Filename(owner))
}

func (a *archive) remove(
	owner string,
) (err error) {
	for _, slot := range a.slotsOf(owner) {
		err = errors.Join(err, a.forget(slot))
	}
	a.discard()
	return err
}

func (a *archive) forget(
	slot Slot,
) error {
	if err := unnameLatest(a.pathOf(slot)); err != nil {
		return err
	}
	run := a.latest[slot]
	delete(a.latest, slot)
	a.leave(run)
	return nil
}

func (a *archive) Rename(
	from string,
	to string,
) (err error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	owner, next := filename.Filename(from), filename.Filename(to)
	moving := a.slotsOf(owner)
	if len(moving) == 0 || owner == next {
		return nil
	}
	if err := a.remove(next); err != nil {
		return err
	}
	for _, slot := range moving {
		err = errors.Join(err, a.move(slot, Slot{owner: next, method: slot.method}))
	}
	return err
}

func (a *archive) move(
	from Slot,
	to Slot,
) error {
	run, old, folder := a.latest[from], a.pathOf(from), a.pathOf(to)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return fmt.Errorf("archive: folder: %w", err)
	}
	if err := nameLatest(folder, run.ID); err != nil {
		return err
	}
	if err := run.Move(folder); err != nil {
		return errors.Join(err, unnameLatest(folder))
	}
	delete(a.latest, from)
	a.latest[to] = run
	err := unnameLatest(old)
	tidy(old)
	return err
}

func (a *archive) slotsOf(
	owner string,
) (found []Slot) {
	for slot := range a.latest {
		if slot.owner != owner {
			continue
		}
		found = append(found, slot)
	}
	return found
}

func (a *archive) leave(
	run *held,
) {
	run.Finish()
	a.left = append(a.left, run)
	a.discard()
}

func (a *archive) discard() {
	a.left = slices.DeleteFunc(a.left, a.isGone)
}

func (a *archive) isGone(
	run *held,
) bool {
	if run.readers > 0 {
		return false
	}
	if err := run.Remove(); err != nil {
		run.report(err)
		return false
	}
	tidy(run.Folder())
	return true
}

func tidy(
	folder string,
) {
	if err := os.Remove(folder); err == nil || errors.Is(err, fs.ErrNotExist) {
		_ = os.Remove(filepath.Dir(folder))
	}
}
