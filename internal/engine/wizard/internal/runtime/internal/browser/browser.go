package browser

import (
	"log/slog"
	"slices"
	"sync"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

type Browser interface {
	Is(
		entry proclist.Entry,
		own []string,
	) bool
	Among(
		entries []proclist.Entry,
		process domainRuntime.Process,
	) []domainRuntime.ProcessID
}

type browser struct {
	find func() (person, bool)
	told sync.Map
}

func New() Browser {
	return &browser{find: findDefault}
}

func (b *browser) Is(
	entry proclist.Entry,
	own []string,
) bool {
	theirs, isKnown := b.find()
	return isKnown && (theirs.isIt(entry) || isCalledLike(theirs, entry, own))
}

func (b *browser) Among(
	entries []proclist.Entry,
	process domainRuntime.Process,
) []domainRuntime.ProcessID {
	if process.IsBrowser || len(entries) == 0 {
		return nil
	}
	theirs, isKnown := b.find()
	if !isKnown {
		return nil
	}

	found := proclist.WithBelow(entries, func(
		entry proclist.Entry,
	) bool {
		return !isOwn(entry, process.Own) && (theirs.isIt(entry) || theirs.isCalledLike(entry))
	})
	found = slices.DeleteFunc(found, func(
		entry proclist.Entry,
	) bool {
		return isOwn(entry, process.Own)
	})
	b.tell(theirs, found)
	return numbersOf(append(found, openersOf(entries, found, process.FirstOne())...))
}

func (b *browser) tell(
	theirs person,
	found []proclist.Entry,
) {
	for _, entry := range found {
		if theirs.isIt(entry) || !theirs.isCalledLike(entry) {
			continue
		}
		if _, isTold := b.told.LoadOrStore(entry.ProcessID, true); isTold {
			continue
		}
		slog.Info("wizard: taken for the person's browser by its name, and left alone", "pid", entry.PID, "path", entry.Path)
	}
}

func isCalledLike(
	theirs person,
	entry proclist.Entry,
	own []string,
) bool {
	return !isOwn(entry, own) && theirs.isCalledLike(entry)
}

func isOwn(
	entry proclist.Entry,
	own []string,
) bool {
	return entry.Path != "" && slices.ContainsFunc(own, func(
		path string,
	) bool {
		return workfs.Inside(path, entry.Path)
	})
}

func numbersOf(
	entries []proclist.Entry,
) []domainRuntime.ProcessID {
	numbers := make([]domainRuntime.ProcessID, 0, len(entries))
	for _, entry := range entries {
		numbers = append(numbers, entry.ProcessID)
	}
	return numbers
}
