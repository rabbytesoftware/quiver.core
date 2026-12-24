package stopping

import (
	"context"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runner"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type fakeProgram struct {
	runtime.Program
	process   domainRuntime.Process
	isRunning bool
	endsOn    domainstep.SignalKind
	signalErr error
	awaitErr  error
	signals   []domainstep.SignalKind
	patiences []time.Duration
}

func (p *fakeProgram) Look() {}

func (p *fakeProgram) Signal(
	_ context.Context,
	kind domainstep.SignalKind,
) error {
	p.signals = append(p.signals, kind)
	if !p.isRunning {
		return runtime.ErrNotRunning
	}
	if kind == p.endsOn {
		p.isRunning = false
	}
	return p.signalErr
}

func (p *fakeProgram) AwaitEnd(
	_ context.Context,
	patience time.Duration,
) error {
	p.patiences = append(p.patiences, patience)
	if !p.isRunning {
		return nil
	}
	return p.awaitErr
}

func (p *fakeProgram) Left() *domainRuntime.Process {
	if !p.isRunning {
		return nil
	}
	return &p.process
}

type fakeRuntime struct {
	runtime.Runtime
	program *fakeProgram
	ended   []domainRuntime.Process
	endErr  error
	unread  error
}

func (r *fakeRuntime) Program(
	process domainRuntime.Process,
) runtime.Program {
	r.program.process = process
	return r.program
}

func (r *fakeRuntime) Identify(
	pid int,
) (domainRuntime.ProcessID, error) {
	if r.unread != nil {
		return domainRuntime.ProcessID{}, r.unread
	}
	if !r.program.isRunning {
		return domainRuntime.ProcessID{}, runtime.ErrNobody
	}
	return domainRuntime.ProcessID{PID: pid, Birth: "1"}, nil
}

func (r *fakeRuntime) End(
	_ context.Context,
	process domainRuntime.Process,
	_ time.Duration,
) error {
	r.ended = append(r.ended, process)
	r.program.isRunning = r.endErr != nil
	return r.endErr
}

type fakeRunner struct {
	runner.Runner
	run func(
		ctx context.Context,
		target models.Target,
	) domainRuntime.ExecutionOutcome
}

func (r fakeRunner) Run(
	ctx context.Context,
	_ models.RunRequest,
	target models.Target,
	_ *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	return r.run(ctx, target)
}
