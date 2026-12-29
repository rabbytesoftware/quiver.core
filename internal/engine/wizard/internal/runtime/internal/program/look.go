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
	return slices.Concat(p.noted, p.apart)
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
	p.noted = slices.DeleteFunc(family, p.isApartAlready)
	p.carryOn()
}

func (p *program) familyOf(
	known []domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	known = distinct(slices.Concat(known, p.Present(), []domainRuntime.ProcessID{p.first, p.process.ProcessID}))
	family, err := p.list.Family(p.process, known)
	if err != nil {
		return distinct(slices.Concat(family, slices.DeleteFunc(known, p.isGone)))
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
	isGone := func(
		process domainRuntime.ProcessID,
	) bool {
		return !slices.Contains(family, process)
	}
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
	p.apart = p.apartAmong(p.withThoseApart(entries))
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
	return isSeen && (seen.looks >= settledAfter || p.isApartAlready(process))
}

func (p *program) isApartAlready(
	process domainRuntime.ProcessID,
) bool {
	return slices.Contains(p.apart, process)
}

func (p *program) withThoseApart(
	entries []proclist.Entry,
) []proclist.Entry {
	entries = slices.Clone(entries)
	for process, seen := range p.seen {
		if !p.isApartAlready(process) || slices.Contains(entries, seen.entry) {
			continue
		}
		entries = append(entries, seen.entry)
	}
	return entries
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
	return p.isApartAlready(entry.ProcessID) || p.isApart(entry)
}

func (p *program) carryOn() {
	if p.isOver() || slices.Contains(p.noted, p.process.ProcessID) {
		return
	}
	p.process.ProcessID, p.process.First = p.noted[0], p.first
	p.isNews = true
}
