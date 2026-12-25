package archive

import (
	"errors"
	"fmt"
	"maps"
	"os"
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
	maps.DeleteFunc(a.lost, func(slot Slot, _ *LostError) bool { return slot.owner == owner })
	a.discard()
	return err
}

func (a *archive) lose(
	slot Slot,
	run string,
	cause error,
) error {
	a.lost[slot] = &LostError{run: run, cause: cause}
	if _, ok := a.latest[slot]; !ok {
		return nil
	}
	return a.forget(slot)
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
	moving, lost := a.slotsOf(owner), a.lostOf(owner)
	if owner == next || len(moving)+len(lost) == 0 {
		return nil
	}
	for _, slot := range slices.AppendSeq(slices.Clone(moving), maps.Keys(lost)) {
		err = errors.Join(err, a.clear(slot.of(next)))
	}
	if err != nil {
		return err
	}
	for _, slot := range moving {
		err = errors.Join(err, a.move(slot, slot.of(next)))
	}
	for slot, run := range lost {
		delete(a.lost, slot)
		a.lost[slot.of(next)] = run
	}
	return err
}

func (a *archive) clear(
	slot Slot,
) error {
	delete(a.lost, slot)
	if _, isTaken := a.latest[slot]; !isTaken {
		return nil
	}
	return a.forget(slot)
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
	run.isUnnamed = false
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

func (a *archive) lostOf(
	owner string,
) map[Slot]*LostError {
	lost := maps.Clone(a.lost)
	maps.DeleteFunc(lost, func(slot Slot, _ *LostError) bool { return slot.owner != owner })
	return lost
}

func (a *archive) leave(
	run *held,
) {
	run.Finish()
	run.isUnnamed = false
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
	isRemoved, err := run.RemoveUnwritten(a.isRunning)
	if err != nil {
		run.report(err)
	}
	if isRemoved {
		tidy(run.Folder())
	}
	return isRemoved
}
