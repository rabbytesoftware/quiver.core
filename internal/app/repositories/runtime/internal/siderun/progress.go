package siderun

import (
	"context"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type progress struct {
	owner   *sideRun
	ns      domain.Namespace
	run     domainRuntime.Execution
	step    int
	process domainRuntime.Process
}

func (p *progress) follow(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	for evt := range exec.Events() {
		p.apply(ctx, evt)
	}
}

func (p *progress) apply(
	ctx context.Context,
	evt wizardPkg.Event,
) {
	switch evt.Kind {
	case wizardPkg.EventKindStepStarted:
		p.step = evt.StepIndex
		p.advance(ctx, evt, domainRuntime.StepStatusRunning)
	case wizardPkg.EventKindPID:
		p.process = evt.Process
		cmd := p.command(evt, domainRuntime.StepStatusRunning)
		err := p.owner.try(ctx, cmd)
		evt.Answer(err)
		p.owner.tell(ctx, cmd, err)
	case wizardPkg.EventKindStepCompleted:
		p.process = domainRuntime.Process{}
		p.advance(ctx, evt, domainRuntime.StepStatusCompleted)
	case wizardPkg.EventKindStepFailed:
		p.process = domainRuntime.Process{}
		p.advance(ctx, evt, domainRuntime.StepStatusFailed)
	case wizardPkg.EventKindUnended:
		p.owner.send(ctx, runtimecmds.RecordUnended{Namespace: p.ns, Process: evt.Process})
	case wizardPkg.EventKindSurface, wizardPkg.EventKindSurfaceClosed, wizardPkg.EventKindEnded:
	}
}

func (p *progress) advance(
	ctx context.Context,
	evt wizardPkg.Event,
	status domainRuntime.StepStatus,
) {
	p.owner.send(ctx, p.command(evt, status))
}

func (p *progress) command(
	evt wizardPkg.Event,
	status domainRuntime.StepStatus,
) runtimecmds.AdvanceSide {
	cmd := runtimecmds.AdvanceSide{
		Namespace:   p.ns,
		ExecutionID: p.run.ID,
		StepIndex:   p.step,
		ToStatus:    status,
		Process:     p.process,
	}
	if evt.Err != nil {
		cmd.Error = new(evt.Err.Error())
	}
	if evt.Note != "" {
		cmd.Note = &evt.Note
	}
	return cmd
}
