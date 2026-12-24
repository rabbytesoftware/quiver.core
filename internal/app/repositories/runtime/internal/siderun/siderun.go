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
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type sideRun struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	starter   starter
	printout  runtimeinternal.Printout
	drains    shutdown.Group
}

func SideRun(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	starter starter,
	printout runtimeinternal.Printout,
	drains shutdown.Group,
) error {
	s := &sideRun{axRuntime: axRuntime, starter: starter, printout: printout, drains: drains}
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
	file := s.printout.Open(ctx, rt.Ref, run.Method, run.ID)
	defer s.printout.Close(ctx, rt.Ref, run.Method, run.ID)
	defer func() { _ = file.Close() }()

	exec := s.starter.Start(ctx, wizardPkg.RunRequest{
		Namespace: rt.Ref,
		Method:    run.Method,
		Steps:     stepsOf(run),
		Variables: run.Variables,
		WorkDir:   run.WorkDir,
		PID:       pidOf(rt.Process),
		Beside:    true,
		Output:    file,
	})
	p := &progress{owner: s, ns: rt.Ref, run: run}
	p.follow(ctx, exec)
}

func (s *sideRun) send(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) {
	err := runtimeinternal.SendRetryingConflicts(ctx, s.axRuntime, cmd)
	if err == nil {
		return
	}
	if errors.Is(err, apperrors.ErrExecutionSuperseded) {
		slog.DebugContext(ctx, "side run: event dropped, the run is gone", "ns", cmd.AggregateID())
		return
	}
	slog.ErrorContext(ctx, "side run: recording an event failed", "ns", cmd.AggregateID(), "err", err)
}

func stepsOf(
	run domainRuntime.Execution,
) []domainStep.Step {
	steps := make([]domainStep.Step, len(run.Steps))
	for i, progress := range run.Steps {
		steps[i] = progress.Step
	}
	return steps
}

func pidOf(
	process *domainRuntime.Process,
) int {
	if process == nil {
		return 0
	}
	return process.PID
}
