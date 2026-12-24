//go:build darwin || linux

package proclist

import (
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type member struct {
	domainRuntime.ProcessID
	hasEnded bool
}

func familyOf(
	group []member,
	known []domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, bool) {
	isKnown := func(m member) bool { return slices.Contains(known, m.ProcessID) }
	if !slices.ContainsFunc(group, isKnown) {
		return nil, false
	}

	running := make([]domainRuntime.ProcessID, 0, len(group))
	for _, m := range group {
		if m.hasEnded {
			continue
		}
		running = append(running, m.ProcessID)
	}
	return running, true
}

func runningOf(
	list Proclist,
	known []domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	return slices.DeleteFunc(slices.Clone(known), func(
		process domainRuntime.ProcessID,
	) bool {
		return !list.IsRunning(process)
	})
}

func successorsOf(
	group []member,
	process domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	later := make([]domainRuntime.ProcessID, 0, len(group))
	for _, m := range group {
		if m.hasEnded || !beganAfter(m.ProcessID, process) {
			continue
		}
		later = append(later, m.ProcessID)
	}
	return later
}
