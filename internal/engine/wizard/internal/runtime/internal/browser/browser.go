package browser

import (
	"log/slog"
	"slices"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/command"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

type Browser interface {
	IsNamedIn(
		line string,
		own []string,
	) bool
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
	chosen *chosen
}

func New() Browser {
	return &browser{chosen: &chosen{find: findDefault, now: time.Now}}
}

func (b *browser) IsNamedIn(
	line string,
	own []string,
) bool {
	theirs := b.chosen.ask()
	return slices.ContainsFunc(command.Launched(line), func(
		word string,
	) bool {
		program, isFound := command.Program(word)
		return theirs.isNamed(word) || (isFound && isTheirs(theirs, proclist.Entry{Path: program}, own))
	})
}

func (b *browser) Is(
	entry proclist.Entry,
	own []string,
) bool {
	return isTheirs(b.chosen.recent(), entry, own)
}

func (b *browser) Among(
	entries []proclist.Entry,
	process domainRuntime.Process,
) []domainRuntime.ProcessID {
	if process.IsBrowser || len(entries) == 0 {
		return nil
	}

	theirs := b.chosen.recent()
	found := proclist.WithBelow(entries, func(
		entry proclist.Entry,
	) bool {
		return slices.Contains(process.Spared, entry.ProcessID) ||
			(!isOwn(entry, process.Own) && isTheirs(theirs, entry, process.Own))
	})
	found = slices.DeleteFunc(found, func(
		entry proclist.Entry,
	) bool {
		return isOwn(entry, process.Own)
	})
	tell(theirs, found, process.Spared)
	return numbersOf(append(found, openersOf(entries, found, process.FirstOne())...))
}

func tell(
	theirs person,
	found []proclist.Entry,
	told []domainRuntime.ProcessID,
) {
	for _, entry := range found {
		if slices.Contains(told, entry.ProcessID) || theirs.isIt(entry) || !theirs.isCalledLike(entry) {
			continue
		}
		slog.Info("wizard: taken for the person's browser by its name, and left alone", "pid", entry.PID, "path", entry.Path)
	}
}

func isTheirs(
	theirs person,
	entry proclist.Entry,
	own []string,
) bool {
	return theirs.isIt(entry) || (!isOwn(entry, own) && theirs.isCalledLike(entry))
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
