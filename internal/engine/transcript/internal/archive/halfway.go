package archive

import (
	"errors"
	"maps"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func (a *archive) dropHalfMoved() {
	slotOf := make(map[string]Slot, len(a.latest))
	for slot, run := range maps.Clone(a.latest) {
		other, isTwice := slotOf[run.ID]
		slotOf[run.ID] = slot
		if !isTwice {
			continue
		}
		slotOf[run.ID] = a.keepWhole(run.ID, slot, other)
	}
}

func (a *archive) keepWhole(
	run string,
	one Slot,
	other Slot,
) (kept Slot) {
	if !recording.IsHalfMoved(run, a.pathOf(one), a.pathOf(other)) {
		return one
	}
	if recording.FilesIn(a.pathOf(one), run) < recording.FilesIn(a.pathOf(other), run) {
		one, other = other, one
	}
	a.dropCopy(other)
	return one
}

func (a *archive) dropCopy(
	slot Slot,
) {
	folder := a.pathOf(slot)
	_, err := a.latest[slot].RemoveUnwritten(printsNothing)
	warn(errors.Join(err, unnameLatest(folder)))
	delete(a.latest, slot)
	tidy(folder)
}

func printsNothing(
	domainRuntime.ProcessID,
) bool {
	return false
}
