package program

import (
	"maps"
	"slices"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func (p *program) Left() *domainRuntime.Process {
	if p.isOver() {
		return nil
	}
	left := p.process
	return &left
}

func (p *program) Rest() []proclist.Entry {
	return p.list.Describe(p.noted)
}

func (p *program) Present() []domainRuntime.ProcessID {
	return slices.Concat(p.noted, p.process.Spared, p.apart)
}

func (p *program) isOver() bool {
	return len(p.noted) == 0
}

func (p *program) NoteFirstOver() {
	p.isFirstOver = true
}

func (p *program) isToldOver(
	process domainRuntime.ProcessID,
) bool {
	return p.isFirstOver && process == p.first
}

func (p *program) Look() {
	p.lookFrom(nil)
	if p.isOver() {
		p.lookFrom(nil)
	}
}

func (p *program) lookFrom(
	known []domainRuntime.ProcessID,
) {
	family := slices.DeleteFunc(p.familyOf(known), p.isToldOver)
	p.forget(family)
	p.meet(family)
	p.noted = slices.DeleteFunc(family, p.isLeftAlone)
	p.carryOn()
}

func (p *program) familyOf(
	known []domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	known = distinct(slices.Concat(known, p.Present(), []domainRuntime.ProcessID{p.first, p.process.ProcessID}))
	family, err := p.list.Family(p.process, known)
	if err != nil {
		return slices.DeleteFunc(known, p.isGone)
	}
	return distinct(family)
}

func distinct(
	processes []domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	found := make([]domainRuntime.ProcessID, 0, len(processes))
	for _, process := range processes {
		if slices.Contains(found, process) {
			continue
		}
		found = append(found, process)
	}
	return found
}

func (p *program) forget(
	family []domainRuntime.ProcessID,
) {
	isGone := func(process domainRuntime.ProcessID) bool { return !slices.Contains(family, process) }
	p.process.Spared = slices.DeleteFunc(slices.Clone(p.process.Spared), isGone)
	p.apart = slices.DeleteFunc(p.apart, isGone)
	maps.DeleteFunc(p.seen, func(
		process domainRuntime.ProcessID,
		_ sight,
	) bool {
		return isGone(process)
	})
}

func (p *program) meet(
	family []domainRuntime.ProcessID,
) {
	unsettled := slices.DeleteFunc(slices.Clone(family), p.isSettled)
	if len(unsettled) == 0 {
		return
	}
	entries := p.list.Describe(unsettled)
	p.see(entries)
	p.judge(entries)
}

func (p *program) see(
	entries []proclist.Entry,
) {
	for _, entry := range entries {
		p.seen[entry.ProcessID] = sight{entry: entry, looks: p.seen[entry.ProcessID].looks + 1}
	}
}

func (p *program) isSettled(
	process domainRuntime.ProcessID,
) bool {
	seen, isSeen := p.seen[process]
	return isSeen && (seen.looks >= settledAfter || p.isLeftAlone(process))
}

func (p *program) isLeftAlone(
	process domainRuntime.ProcessID,
) bool {
	return slices.Contains(p.process.Spared, process) || slices.Contains(p.apart, process)
}

func (p *program) judge(
	entries []proclist.Entry,
) {
	if len(entries) == 0 {
		return
	}
	if !p.process.IsBrowser && slices.ContainsFunc(entries, p.isFirstTheBrowser) {
		p.process.IsBrowser, p.isNews = true, true
	}
	entries = p.withThoseLeftAlone(entries)
	for _, process := range p.browser.Among(entries, p.process) {
		p.spare(process)
	}
	p.apart = p.apartAmong(entries)
}

func (p *program) isFirstTheBrowser(
	entry proclist.Entry,
) bool {
	return entry.ProcessID == p.first && p.browser.Is(entry, p.process.Own)
}

func (p *program) withThoseLeftAlone(
	entries []proclist.Entry,
) []proclist.Entry {
	entries = slices.Clone(entries)
	for process, seen := range p.seen {
		if !p.isLeftAlone(process) || slices.Contains(entries, seen.entry) {
			continue
		}
		entries = append(entries, seen.entry)
	}
	return entries
}

func (p *program) spare(
	process domainRuntime.ProcessID,
) {
	if slices.Contains(p.process.Spared, process) {
		return
	}
	p.isNews = p.isNews || !p.isOneMoreOfASpared(process)
	p.process.Spared = append(p.process.Spared, process)
}

func (p *program) isOneMoreOfASpared(
	process domainRuntime.ProcessID,
) bool {
	entry := p.seen[process].entry
	return slices.ContainsFunc(p.process.Spared, func(
		spared domainRuntime.ProcessID,
	) bool {
		return spared.PID == entry.Parent && p.seen[spared].entry.Path == entry.Path
	})
}

func (p *program) apartAmong(
	entries []proclist.Entry,
) []domainRuntime.ProcessID {
	apart := make([]domainRuntime.ProcessID, 0, len(entries))
	for _, entry := range proclist.WithBelow(entries, p.isRootApart) {
		apart = append(apart, entry.ProcessID)
	}
	return apart
}

func (p *program) isRootApart(
	entry proclist.Entry,
) bool {
	return slices.Contains(p.apart, entry.ProcessID) || p.isApart(entry)
}

func (p *program) carryOn() {
	if p.isOver() || slices.Contains(p.noted, p.process.ProcessID) {
		return
	}
	p.process.ProcessID, p.process.First = p.noted[0], p.first
	p.isNews = true
}
