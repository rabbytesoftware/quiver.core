package siderun

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type sideRun struct {
	axRuntime   asynx.Asynx[domainRuntime.ArrowRuntime]
	starter     starter
	printout    printout
	drains      shutdown.Group
	followPorts func(
		ctx context.Context,
		ns domain.Namespace,
	)
	putOff func(
		ctx context.Context,
		ns domain.Namespace,
		err error,
		again func(
			ctx context.Context,
		),
	)
}

func SideRun(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	starter starter,
	printout printout,
	drains shutdown.Group,
	followPorts func(
		ctx context.Context,
		ns domain.Namespace,
	),
	putOff func(
		ctx context.Context,
		ns domain.Namespace,
		err error,
		again func(
			ctx context.Context,
		),
	),
) error {
	s := &sideRun{
		axRuntime: axRuntime, starter: starter, printout: printout, drains: drains, followPorts: followPorts, putOff: putOff,
	}
	if _, err := axRuntime.Subscribe(asynx.Topic("runtime.side_begun.*"), s.onBegun); err != nil {
		return fmt.Errorf("side run: subscribe: %w", err)
	}
	return nil
}

func (s *sideRun) onBegun(
	ctx context.Context,
	evt asynxModels.Event[domainRuntime.ArrowRuntime],
) {
	ctx = context.WithoutCancel(ctx)
	s.drains.Go(ctx, func(context.Context) { s.run(ctx, evt.Aggregate) })
}

func (s *sideRun) run(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	run := *rt.SideRun
	s.followPorts(ctx, rt.Ref)
	defer s.followPorts(ctx, rt.Ref)
	sheet := s.printout.Open(ctx, rt.Ref, run.Method, run.ID)

	exec := s.starter.Start(ctx, wizardPkg.RunRequest{
		ID:        run.ID,
		Namespace: rt.Ref,
		Method:    run.Method,
		Steps:     run.PlannedSteps(),
		Variables: run.Variables,
		WorkDir:   run.WorkDir,
		Process:   processOf(rt),
		Beside:    true,
		Output:    wizardPkg.Output(sheet),
	})
	p := &progress{owner: s, ns: rt.Ref, run: run}
	p.follow(ctx, exec)
	_ = sheet.File.Close()
	s.printout.Close(ctx, rt.Ref, run.Method, run.ID)
	s.write(ctx, side.End{Namespace: rt.Ref, ExecutionID: run.ID, Outcome: exec.Outcome()})
}

func (s *sideRun) write(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) {
	err := s.try(ctx, cmd)
	s.tell(ctx, cmd, err)
	if err == nil {
		return
	}
	ns := domain.Namespace(cmd.AggregateID())
	s.putOff(ctx, ns, fmt.Errorf("write %s: %w", cmd.EventName(), err), func(ctx context.Context) {
		s.write(ctx, cmd)
		s.followPorts(ctx, ns)
	})
}

func (s *sideRun) send(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) {
	s.tell(ctx, cmd, s.try(ctx, cmd))
}

func (s *sideRun) try(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) error {
	return runtimeinternal.SendRetryingConflicts(ctx, s.axRuntime, cmd)
}

func (s *sideRun) tell(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
	err error,
) {
	if err == nil {
		return
	}
	if errors.Is(err, apperrors.ErrExecutionSuperseded) {
		slog.DebugContext(ctx, "side run: event dropped, the run is gone", "ns", cmd.AggregateID())
		return
	}
	slog.ErrorContext(ctx, "side run: recording an event failed", "ns", cmd.AggregateID(), "err", err)
}

func processOf(
	rt domainRuntime.ArrowRuntime,
) domainRuntime.Process {
	if rt.Process == nil {
		return domainRuntime.Process{}
	}
	return *rt.Process
}
