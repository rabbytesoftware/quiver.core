package stopping

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runner"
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
	runner  runner.Runner
	runtime runtime.Runtime
}

func New(
	steps runner.Runner,
	programs runtime.Runtime,
) Stopping {
	return &stopping{runner: steps, runtime: programs}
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

	program := s.runtime.Program(process)
	target := &target{program: program, patience: models.SignalPatience}
	outcome := s.runner.Run(ctx, req, target, exec)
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
		return s.runner.Run(ctx, req, nil, exec)
	}

	program := s.whoeverHas(process.PID)
	outcome := s.runner.Run(ctx, req, stranger{program: program}, exec)
	var err error
	if outcome == domainRuntime.ExecutionOutcomeSuccess {
		err = program.AwaitEnd(ctx, models.SignalPatience)
	}
	program.Look()
	if program.Left() == nil {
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

func (s *stopping) whoeverHas(
	pid int,
) runtime.Program {
	found, err := s.runtime.Identify(pid)
	if err != nil {
		found = domainRuntime.ProcessID{}
	}
	return s.runtime.Program(domainRuntime.Process{Family: domainRuntime.Family{ProcessID: found}})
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
