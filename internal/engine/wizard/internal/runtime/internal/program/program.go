package program

import (
	"context"
	"fmt"
	"slices"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/browser"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const (
	poll      = 50 * time.Millisecond
	lookEvery = time.Second
)

type Program interface {
	Signal(
		kind domainstep.SignalKind,
	) error
	AwaitEnd(
		ctx context.Context,
		patience time.Duration,
	) error
	Follow(
		ctx context.Context,
		every time.Duration,
		moved func(
			process domainRuntime.Process,
		),
	) bool
	Linger(
		ctx context.Context,
		every time.Duration,
		patience time.Duration,
		moved func(
			process domainRuntime.Process,
		),
	) bool
	Left() *domainRuntime.Process
	Rest() []proclist.Entry
	Without(
		isApart func(
			entry proclist.Entry,
		) bool,
	) Program
}

type program struct {
	list    proclist.Proclist
	browser browser.Browser
	ticker  func(
		every time.Duration,
	) (<-chan time.Time, func())
	first   domainRuntime.ProcessID
	process domainRuntime.Process
	noted   []domainRuntime.ProcessID
	spared  []domainRuntime.ProcessID
	isApart func(
		entry proclist.Entry,
	) bool
}

func New(
	list proclist.Proclist,
	theirs browser.Browser,
	ticker func(
		every time.Duration,
	) (<-chan time.Time, func()),
	process domainRuntime.Process,
) Program {
	process.Group = groupOf(process)
	return &program{list: list, browser: theirs, ticker: ticker, first: process.FirstOne(), process: process}
}

func (p *program) Without(
	isApart func(
		entry proclist.Entry,
	) bool,
) Program {
	rest := New(p.list, p.browser, p.ticker, p.process).(*program)
	rest.isApart = isApart
	return rest
}

func (p *program) Rest() []proclist.Entry {
	p.look()
	return p.list.Describe(p.noted)
}

func (p *program) Signal(
	kind domainstep.SignalKind,
) error {
	p.look()
	if p.isOver() {
		return ErrNotRunning
	}
	return p.send(kind)
}

func (p *program) AwaitEnd(
	ctx context.Context,
	patience time.Duration,
) error {
	expired, stop := p.ticker(max(patience, poll))
	defer stop()

	if p.await(ctx, poll, expired, func(domainRuntime.Process) {}) {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w after %s", ErrStillRunning, patience)
}

func (p *program) Follow(
	ctx context.Context,
	every time.Duration,
	moved func(
		process domainRuntime.Process,
	),
) bool {
	return p.await(ctx, every, nil, moved)
}

func (p *program) Linger(
	ctx context.Context,
	every time.Duration,
	patience time.Duration,
	moved func(
		process domainRuntime.Process,
	),
) bool {
	expired, stop := p.ticker(patience)
	defer stop()
	return p.await(ctx, every, expired, moved)
}

func (p *program) await(
	ctx context.Context,
	every time.Duration,
	expired <-chan time.Time,
	moved func(
		process domainRuntime.Process,
	),
) bool {
	ticks, stop := p.ticker(every)
	defer stop()

	rounds := max(1, int(lookEvery/every))
	for round := 1; !p.isOver(); round++ {
		p.name(moved)
		if !isNext(ctx, ticks, expired) {
			return p.isOver()
		}
		p.lookIn(round % rounds)
	}
	return true
}

func (p *program) name(
	moved func(
		process domainRuntime.Process,
	),
) {
	if p.move() {
		moved(p.process)
	}
}

func (p *program) lookIn(
	rounds int,
) {
	if rounds == 0 {
		p.look()
	}
}

func isNext(
	ctx context.Context,
	ticks <-chan time.Time,
	expired <-chan time.Time,
) bool {
	select {
	case <-ticks:
		return true
	case <-expired:
		return false
	case <-ctx.Done():
		return false
	}
}

func (p *program) Left() *domainRuntime.Process {
	p.look()
	if p.isOver() {
		return nil
	}
	p.move()
	left := p.process
	return &left
}

func (p *program) isOver() bool {
	if !slices.ContainsFunc(p.noted, p.list.IsRunning) {
		p.look()
	}
	return len(p.noted) == 0
}

func (p *program) look() {
	p.lookFrom(append(slices.Clone(p.noted), p.first, p.process.ProcessID))
}

func (p *program) lookFrom(
	known []domainRuntime.ProcessID,
) {
	family, err := p.list.Family(p.process, known)
	if err != nil {
		family = slices.DeleteFunc(known, p.isGone)
	}
	p.spared = p.apartFrom(family)
	p.noted = slices.DeleteFunc(family, func(
		process domainRuntime.ProcessID,
	) bool {
		return slices.Contains(p.spared, process)
	})
}

func (p *program) apartFrom(
	family []domainRuntime.ProcessID,
) []domainRuntime.ProcessID {
	if len(family) == 0 || (len(family) == 1 && family[0] == p.first) {
		return nil
	}
	entries := p.list.Describe(family)
	p.process.IsBrowser = p.process.IsBrowser || slices.ContainsFunc(entries, p.isFirstTheBrowser)
	apart := p.browser.Among(entries, p.process)
	if p.isApart == nil {
		return apart
	}
	for _, entry := range proclist.WithBelow(entries, p.isApart) {
		apart = append(apart, entry.ProcessID)
	}
	return apart
}

func (p *program) isFirstTheBrowser(
	entry proclist.Entry,
) bool {
	return entry.ProcessID == p.first && p.browser.Is(entry, p.process.Own)
}

func (p *program) move() bool {
	if slices.Contains(p.noted, p.process.ProcessID) && !p.isGone(p.process.ProcessID) {
		return false
	}
	at := slices.IndexFunc(p.noted, p.list.IsRunning)
	if at < 0 {
		return false
	}
	p.process.ProcessID, p.process.First = p.noted[at], p.first
	return true
}

func (p *program) isGone(
	process domainRuntime.ProcessID,
) bool {
	return !p.list.IsRunning(process)
}
