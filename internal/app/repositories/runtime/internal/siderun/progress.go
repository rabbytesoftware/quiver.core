package siderun

import (
	"context"
	"time"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type progress struct {
	owner     *sideRun
	ns        domain.Namespace
	run       domainRuntime.Execution
	step      int
	pid       int
	startedAt time.Time
}

func (p *progress) follow(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	for evt := range exec.Events() {
		p.apply(ctx, evt)
	}
	p.owner.send(ctx, runtimecmds.EndSide{Namespace: p.ns, ExecutionID: p.run.ID, Outcome: exec.Outcome()})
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
		p.pid, p.startedAt = evt.PID, evt.StartedAt
		p.advance(ctx, evt, domainRuntime.StepStatusRunning)
	case wizardPkg.EventKindStepCompleted:
		p.advance(ctx, evt, domainRuntime.StepStatusCompleted)
	case wizardPkg.EventKindStepFailed:
		p.advance(ctx, evt, domainRuntime.StepStatusFailed)
	case wizardPkg.EventKindSurface, wizardPkg.EventKindSurfaceClosed, wizardPkg.EventKindEnded:
	}
}

func (p *progress) advance(
	ctx context.Context,
	evt wizardPkg.Event,
	status domainRuntime.StepStatus,
) {
	cmd := runtimecmds.AdvanceSideStep{
		Namespace:   p.ns,
		ExecutionID: p.run.ID,
		StepIndex:   p.step,
		ToStatus:    status,
		PID:         p.pid,
		StartedAt:   p.startedAt,
	}
	if status == domainRuntime.StepStatusFailed {
		cmd.Output = p.owner.printout.LastLines(ctx, p.ns, p.run.Method, p.run.ID)
	}
	if evt.Err != nil {
		cmd.Error = new(evt.Err.Error())
	}
	if evt.Note != "" {
		cmd.Note = &evt.Note
	}
	p.owner.send(ctx, cmd)
}
