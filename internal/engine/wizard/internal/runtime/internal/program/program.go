package program

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const poll = 50 * time.Millisecond

type Program interface {
	Signal(
		kind domainstep.SignalKind,
	) error
	AwaitEnd(
		ctx context.Context,
		patience time.Duration,
	) error
	Left() *domainRuntime.Process
}

type program struct {
	list   proclist.Proclist
	ticker func(
		every time.Duration,
	) (<-chan time.Time, func())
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
	return &program{
		list:    list,
		ticker:  ticker,
		process: process,
		noted:   []domainRuntime.ProcessID{process.ProcessID},
	}
}

func (p *program) Signal(
	kind domainstep.SignalKind,
) error {
	p.note()
	if !p.isRunning() {
		return ErrNotRunning
	}
	return p.send(kind)
}

func (p *program) AwaitEnd(
	ctx context.Context,
	patience time.Duration,
) error {
	waiting, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	ticks, stop := p.ticker(poll)
	defer stop()

	p.note()
	for p.isRunning() && tick.Await(waiting, ticks) {
		p.note()
	}
	if !p.isRunning() {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w after %s", ErrStillRunning, patience)
}

func (p *program) Left() *domainRuntime.Process {
	left := p.process
	if p.list.IsRunning(left.ProcessID) {
		return &left
	}
	at := slices.IndexFunc(p.noted, p.list.IsRunning)
	if at < 0 {
		return nil
	}
	left.ProcessID = p.noted[at]
	return &left
}

func (p *program) isRunning() bool {
	return slices.ContainsFunc(p.noted, p.list.IsRunning)
}
