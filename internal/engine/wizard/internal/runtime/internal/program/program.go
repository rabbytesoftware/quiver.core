package program

import (
	"context"
	"fmt"
	"slices"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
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
	Left() *domainRuntime.Process
}

type program struct {
	list   proclist.Proclist
	ticker func(
		every time.Duration,
	) (<-chan time.Time, func())
	first   domainRuntime.ProcessID
	process domainRuntime.Process
	noted   []domainRuntime.ProcessID
}

func New(
	list proclist.Proclist,
	ticker func(
		every time.Duration,
	) (<-chan time.Time, func()),
	process domainRuntime.Process,
) Program {
	process.Group = groupOf(process)
	return &program{list: list, ticker: ticker, first: process.ProcessID, process: process}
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
	known := append(slices.Clone(p.noted), p.first)
	family, err := p.list.Family(p.process.Group, known)
	if err != nil {
		family = slices.DeleteFunc(known, p.isGone)
	}
	p.noted = family
}

func (p *program) move() bool {
	if slices.Contains(p.noted, p.process.ProcessID) && !p.isGone(p.process.ProcessID) {
		return false
	}
	at := slices.IndexFunc(p.noted, p.list.IsRunning)
	if at < 0 {
		return false
	}
	p.process.ProcessID = p.noted[at]
	return true
}

func (p *program) isGone(
	process domainRuntime.ProcessID,
) bool {
	return !p.list.IsRunning(process)
}
