package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

func (p *baseProcess) kill(
	ctx context.Context,
) {
	p.noteKilled(ctx)
	if !p.isKilled.Load() {
		return
	}
	process := p.latest()
	if err := p.end(ctx, process); err != nil {
		slog.WarnContext(ctx, "wizard: a program can't be ended", "pid", process.PID, "program", p.cmd.Path, "err", err)
	}
}

func (p *baseProcess) noteKilled(
	ctx context.Context,
) {
	p.mu.Lock()
	defer p.mu.Unlock()
	mayGoOn := p.patience > 0 && isToGoOnWithoutUs(ctx)
	isFirstOver := p.isFirstOver || hasEnded(p.started.PID)
	p.isKilled.Store(!mayGoOn || !isFirstOver)
	if mayGoOn && !isFirstOver {
		p.endFirstAlone(ctx)
	}
}

func (p *baseProcess) endFirstAlone(
	ctx context.Context,
) {
	refusal := p.endAlone(p.cmd.Process)
	isByItself := endsByItself(p.started.PID, p.grace)
	p.isKilled.Store(!isByItself)
	if refusal == nil || isByItself {
		return
	}
	slog.WarnContext(ctx, "wizard: the first process of a program can't be ended alone", "pid", p.started.PID, "err", refusal)
}

func (p *baseProcess) end(
	ctx context.Context,
	process domainRuntime.Process,
) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.grace)
	defer cancel()
	running := p.openKnown(process)
	err := running.Signal(ctx, domainstep.SignalKindKill)
	if errors.Is(err, program.ErrNotRunning) {
		return nil
	}
	if err == nil {
		err = running.AwaitEnd(ctx, p.grace)
	}
	if err != nil {
		return fmt.Errorf("process: end %d: %w", process.PID, err)
	}
	return nil
}

func (p *baseProcess) endAll(
	ctx context.Context,
) error {
	if !p.started.IsIdentified() {
		return p.endFirst()
	}
	return p.end(ctx, p.started)
}

func (p *baseProcess) endFirst() error {
	err := endUnknown(p.cmd.Process)
	if err == nil || errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return fmt.Errorf("process: end %d: %w", p.cmd.Process.Pid, err)
}

func isToGoOnWithoutUs(
	ctx context.Context,
) bool {
	return errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(context.Cause(ctx), shutdown.ErrEnding)
}
