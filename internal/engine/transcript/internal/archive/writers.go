package archive

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (a *archive) NoteWriters(
	slot Slot,
	run string,
	writers []domainRuntime.ProcessID,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	written, isKept := a.find(slot, run)
	if !isKept {
		return ErrNoRun
	}
	noted := slices.Clone(writers)
	for _, writer := range written.Writers() {
		if slices.Contains(noted, writer) || !a.isRunning(writer) {
			continue
		}
		noted = append(noted, writer)
	}
	return written.NoteWriters(noted)
}

func (a *archive) find(
	slot Slot,
	run string,
) (*held, bool) {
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
