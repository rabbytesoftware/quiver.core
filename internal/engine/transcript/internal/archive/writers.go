package archive

import (
	"errors"
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript/internal/recording"
)

func (a *archive) NoteWriters(
	slot Slot,
	run string,
	writers []domainRuntime.ProcessID,
) error {
	written, isKept := a.find(slot, run)
	if !isKept {
		return ErrNoRun
	}
	err := written.NoteWriters(writers, a.isRunning)
	if errors.Is(err, recording.ErrNoFile) {
		return ErrNoRun
	}
	return err
}

func (a *archive) find(
	slot Slot,
	run string,
) (*held, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if last, ok := a.latest[slot]; ok && last.ID == run {
		return last, true
	}
	at := slices.IndexFunc(a.left, func(
		left *held,
	) bool {
		return left.ID == run
	})
	if at < 0 {
		return nil, false
	}
	return a.left[at], true
}
