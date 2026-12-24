package browser

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const opener = "xdg-open"

func openersOf(
	entries []proclist.Entry,
	found []proclist.Entry,
	first domainRuntime.ProcessID,
) []proclist.Entry {
	return slices.DeleteFunc(slices.Clone(entries), func(
		entry proclist.Entry,
	) bool {
		return entry.Name != opener || entry.ProcessID == first || !startedOnly(entry, entries, found)
	})
}

func startedOnly(
	parent proclist.Entry,
	entries []proclist.Entry,
	found []proclist.Entry,
) bool {
	children := slices.DeleteFunc(slices.Clone(entries), func(
		entry proclist.Entry,
	) bool {
		return entry.Parent != parent.PID
	})
	return len(children) > 0 && !slices.ContainsFunc(children, func(
		child proclist.Entry,
	) bool {
		return !slices.Contains(found, child)
	})
}
