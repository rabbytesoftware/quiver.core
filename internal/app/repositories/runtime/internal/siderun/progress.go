package siderun

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type progress struct {
	owner   *sideRun
	ns      domain.Namespace
	run     domainRuntime.Execution
	step    int
	process domainRuntime.ProcessID
}

func (p *progress) follow(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	for evt := range exec.Events() {
		p.apply(ctx, evt)
	}
	p.owner.send(ctx, side.End{Namespace: p.ns, ExecutionID: p.run.ID, Outcome: exec.Outcome()})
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
		p.advance(ctx, evt, domainRuntime.StepStatusRunning)
	case wizardPkg.EventKindStepCompleted:
		p.process = domainRuntime.ProcessID{}
		p.advance(ctx, evt, domainRuntime.StepStatusCompleted)
	case wizardPkg.EventKindStepFailed:
		p.process = domainRuntime.ProcessID{}
		p.advance(ctx, evt, domainRuntime.StepStatusFailed)
	case wizardPkg.EventKindSurface, wizardPkg.EventKindSurfaceClosed, wizardPkg.EventKindEnded:
	}
}

func (p *progress) advance(
	ctx context.Context,
	evt wizardPkg.Event,
	status domainRuntime.StepStatus,
) {
	cmd := side.Advance{
		Namespace:   p.ns,
		ExecutionID: p.run.ID,
		StepIndex:   p.step,
		ToStatus:    status,
		Process:     p.process,
	}
	if status == domainRuntime.StepStatusFailed {
		cmd.Output = p.owner.printout.LastLines(ctx, p.ns, p.run.Method, p.run.ID, transcript.Part{
			From: evt.Printed.From,
			To:   evt.Printed.To,
		})
	}
	if evt.Err != nil {
		cmd.Error = new(evt.Err.Error())
	}
	if evt.Note != "" {
		cmd.Note = &evt.Note
	}
	p.owner.send(ctx, cmd)
}
