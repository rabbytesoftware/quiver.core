package program

import (
	"context"
	"errors"
	"fmt"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/browser"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/workfs"
)

const (
	poll      = 50 * time.Millisecond
	lookEvery = time.Second
)

type Program interface {
	Look()
	NoteFirstOver()
	Left() *domainRuntime.Process
	Rest() []proclist.Entry
	Present() []domainRuntime.ProcessID
	Signal(
		ctx context.Context,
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
	isApart func(
		entry proclist.Entry,
	) bool

	first   domainRuntime.ProcessID
	process domainRuntime.Process
	noted   []domainRuntime.ProcessID
	apart   []domainRuntime.ProcessID
	seen    map[domainRuntime.ProcessID]sight
	isNews  bool

	isFirstOver bool

	isToDie bool
	refused error
}

func New(
	list proclist.Proclist,
	theirs browser.Browser,
	ticker func(
		every time.Duration,
	) (<-chan time.Time, func()),
	process domainRuntime.Process,
) Program {
	process.Group, process.Own = groupOf(process), workfs.AllResolved(process.Own)
	return &program{
		list:    list,
		browser: theirs,
		ticker:  ticker,
		isApart: isNobody,
		first:   process.FirstOne(),
		process: process,
		seen:    make(map[domainRuntime.ProcessID]sight),
	}
}

func isNobody(
	proclist.Entry,
) bool {
	return false
}

func (p *program) Without(
	isApart func(
		entry proclist.Entry,
	) bool,
) Program {
	rest := New(p.list, p.browser, p.ticker, p.process).(*program)
	rest.isFirstOver = p.isFirstOver
	if isApart != nil {
		rest.isApart = isApart
	}
	return rest
}

func (p *program) Signal(
	ctx context.Context,
	kind domainstep.SignalKind,
) error {
	p.Look()
	if p.isOver() {
		return ErrNotRunning
	}
	p.isToDie = p.isToDie || kind == domainstep.SignalKindKill
	return p.send(ctx, kind)
}

func (p *program) AwaitEnd(
	ctx context.Context,
	patience time.Duration,
) error {
	expired, stop := p.ticker(max(patience, poll))
	defer stop()

	p.await(ctx, poll, expired, tellNobody)
	if p.isOver() {
		return nil
	}
	if ctx.Err() != nil {
		return errors.Join(ctx.Err(), p.refused)
	}
	return errors.Join(fmt.Errorf("%w after %s", ErrStillRunning, patience), p.refused)
}

func (p *program) Follow(
	ctx context.Context,
	every time.Duration,
	moved func(
		process domainRuntime.Process,
	),
) bool {
	p.await(ctx, every, nil, moved)
	return p.isOver()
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
	p.await(ctx, every, expired, moved)
	return p.isOver()
}

func (p *program) await(
	ctx context.Context,
	every time.Duration,
	expired <-chan time.Time,
	moved func(
		process domainRuntime.Process,
	),
) {
	ticks, stop := p.ticker(every)
	defer stop()

	rounds := max(1, int(lookEvery/every))
	for round := 0; ; round++ {
		p.keepUp(ctx, round%rounds == 0)
		if p.isOver() {
			return
		}
		p.tell(moved)
		if !isNext(ctx, ticks, expired) {
			break
		}
	}
	p.Look()
}

func (p *program) keepUp(
	ctx context.Context,
	isDue bool,
) {
	if !isDue && !p.isGone(p.process.ProcessID) {
		return
	}
	p.Look()
	p.killAgain(ctx)
}

func (p *program) killAgain(
	ctx context.Context,
) {
	if !p.isToDie || p.isOver() {
		return
	}
	bound, cancel := context.WithTimeout(ctx, lookEvery)
	defer cancel()
	p.refused = p.send(bound, domainstep.SignalKindKill)
}

func (p *program) tell(
	moved func(
		process domainRuntime.Process,
	),
) {
	if !p.isNews {
		return
	}
	p.isNews = false
	moved(p.process)
}

func tellNobody(
	domainRuntime.Process,
) {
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

func (p *program) isGone(
	process domainRuntime.ProcessID,
) bool {
	return !p.list.IsRunning(process)
}
