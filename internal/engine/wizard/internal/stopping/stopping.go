package stopping

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type Stopping interface {
	Stop(
		ctx context.Context,
		req models.RunRequest,
		stopped *models.ExecutionImpl,
		exec *models.ExecutionImpl,
	) domainRuntime.ExecutionOutcome
}

type stopping struct {
	run     RunFn
	runtime runtime.Runtime
}

func New(
	run RunFn,
	programs runtime.Runtime,
) Stopping {
	return &stopping{run: run, runtime: programs}
}

func (s *stopping) Stop(
	ctx context.Context,
	req models.RunRequest,
	stopped *models.ExecutionImpl,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	process := processOf(req, stopped)
	if stopped == nil && !process.IsIdentified() {
		return s.withoutIdentity(ctx, req, process, exec)
	}
	return s.identified(ctx, req, process, exec)
}

func (s *stopping) identified(
	ctx context.Context,
	req models.RunRequest,
	process domainRuntime.Process,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	program := s.runtime.Program(process)
	target := &target{program: program, patience: models.SignalPatience}
	outcome := s.run(ctx, req, target, exec)
	err := target.settle(ctx)
	if ctx.Err() != nil && isAnother(process, req.Process) {
		s.endLateStart(ctx, req.Namespace, process)
	}
	program.Look()
	exec.Leave(program.Left())
	if err == nil || ctx.Err() != nil {
		return outcome
	}
	tellFailed(req, exec, err)
	return domainRuntime.ExecutionOutcomeFailed
}

func (s *stopping) withoutIdentity(
	ctx context.Context,
	req models.RunRequest,
	process domainRuntime.Process,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	if process.PID <= 0 {
		return s.run(ctx, req, nil, exec)
	}

	whose := strangerWith(s.runtime, process.PID)
	outcome := s.run(ctx, req, whose, exec)
	var err error
	if outcome == domainRuntime.ExecutionOutcomeSuccess {
		err = whose.await(ctx, models.SignalPatience)
	}
	if !whose.isThere() {
		return outcome
	}
	exec.Leave(&process)
	if ctx.Err() != nil {
		return outcome
	}
	if err != nil {
		tellFailed(req, exec, fmt.Errorf("%w: %w", ErrNotRecognised, err))
	}
	return domainRuntime.ExecutionOutcomeFailed
}

func tellFailed(
	req models.RunRequest,
	exec *models.ExecutionImpl,
	err error,
) {
	if last := len(req.Steps) - 1; last >= 0 {
		exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: last, Err: err})
	}
}

func processOf(
	req models.RunRequest,
	stopped *models.ExecutionImpl,
) domainRuntime.Process {
	if stopped == nil {
		return req.Process
	}
	found := stopped.Halt()
	if !found.IsIdentified() {
		return req.Process
	}
	return found
}

func isAnother(
	found domainRuntime.Process,
	recorded domainRuntime.Process,
) bool {
	return found.ProcessID != recorded.ProcessID && found.Group != recorded.Group
}

func (s *stopping) endLateStart(
	ctx context.Context,
	ns domain.Namespace,
	process domainRuntime.Process,
) {
	slog.InfoContext(ctx, "wizard: ending a program that started after its stop", "ns", ns, "pid", process.PID)
	if err := s.runtime.End(ctx, process, models.SignalPatience); err != nil {
		slog.ErrorContext(ctx, "wizard: that program can't be ended", "ns", ns, "pid", process.PID, "err", err)
	}
}
