package proclist

import "slices"

func WithBelow(
	entries []Entry,
	isRoot func(
		entry Entry,
	) bool,
) []Entry {
	found := make(map[int]Entry, len(entries))
	for before := -1; before != len(found); {
		before = len(found)
		descend(entries, found, isRoot)
	}
	return slices.DeleteFunc(slices.Clone(entries), func(
		entry Entry,
	) bool {
		_, isFound := found[entry.PID]
		return !isFound
	})
}

func descend(
	entries []Entry,
	found map[int]Entry,
	isRoot func(
		entry Entry,
	) bool,
) {
	for _, entry := range entries {
		if _, isFound := found[entry.PID]; isFound || (!isStartedBy(entry, found) && !isRoot(entry)) {
			continue
		}
		found[entry.PID] = entry
	}
}

func isStartedBy(
	entry Entry,
	found map[int]Entry,
) bool {
	parent, isFound := found[entry.Parent]
	return isFound && !entry.StartedAt.Before(parent.StartedAt)
}
