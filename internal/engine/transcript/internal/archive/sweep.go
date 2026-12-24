package archive

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func (a *archive) sweep() {
	for _, owner := range foldersIn(a.folder) {
		a.sweepOwner(owner)
	}
}

func (a *archive) sweepOwner(
	owner string,
) {
	for _, method := range foldersIn(filepath.Join(a.folder, owner)) {
		a.sweepSlot(Slot{owner: owner, method: method})
	}
}

func (a *archive) sweepSlot(
	slot Slot,
) {
	folder := a.pathOf(slot)
	last, err := loadLatest(folder, a.half)
	isGone := errors.Is(err, fs.ErrNotExist) || errors.Is(err, recording.ErrNoFile)
	kept := a.stillWritten(folder, last)
	a.left = append(a.left, kept...)
	if last != nil {
		last.Finish()
		a.latest[slot] = last
		kept = append(kept, last)
	}
	if err != nil {
		warn(unnameLatest(folder))
	}
	if err != nil && !isGone {
		warn(err)
		return
	}
	warn(keepOnly(folder, kept))
}

func (a *archive) stillWritten(
	folder string,
	last *held,
) (left []*held) {
	written, err := recording.Written(folder)
	warn(err)
	for _, id := range written {
		run, err := load(folder, id, a.half)
		warn(err)
		isLast := last != nil && last.ID == id
		if isLast || err != nil || !run.isWritten(a.isRunning) {
			continue
		}
		run.Finish()
		left = append(left, run)
	}
	return left
}
