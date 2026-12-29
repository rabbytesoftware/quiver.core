package supervision

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/supervision/internal/beside"
)

type StepRunner func(
	ctx context.Context,
	req models.RunRequest,
	program wizrt.Program,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome

type Supervision interface {
	Begin(
		req models.RunRequest,
	) *models.ExecutionImpl
	Run(
		ctx context.Context,
		req models.RunRequest,
		exec *models.ExecutionImpl,
		runSteps StepRunner,
	) domainRuntime.ExecutionOutcome
	Resume(
		ctx context.Context,
		req models.RunRequest,
		opensSurface func(steps []domainstep.Step) bool,
	) models.Execution
}

type supervision struct {
	runtime wizrt.Runtime
	mu      sync.Mutex
	runs    map[string]*models.ExecutionImpl
	beside  beside.Runs
}

func New(
	runtime wizrt.Runtime,
) Supervision {
	return &supervision{runtime: runtime, runs: map[string]*models.ExecutionImpl{}, beside: beside.New()}
}

func (s *supervision) Begin(
	req models.RunRequest,
) *models.ExecutionImpl {
	exec := models.NewExecution()
	if req.ID == "" || req.Beside != "" {
		return exec
	}
	s.beside.Open(req.ID)
	if req.Stops != "" {
		return exec
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[req.ID] = exec
	return exec
}

func (s *supervision) forget(
	req models.RunRequest,
	exec *models.ExecutionImpl,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runs[req.ID] == exec {
		delete(s.runs, req.ID)
	}
}

func (s *supervision) runToStop(
	req models.RunRequest,
) *models.ExecutionImpl {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs[req.Stops]
}

func (s *supervision) Resume(
	ctx context.Context,
	req models.RunRequest,
	opensSurface func(steps []domainstep.Step) bool,
) models.Execution {
	exec := models.NewExecution()
	program, err := s.runtime.Take(ctx, req.PID, req.StartedAt)
	livesOnDetached := errors.Is(err, wizrt.ErrStartUnknown) || err == nil && opensSurface(req.Steps)
	if livesOnDetached {
		exec.Emit(models.Event{Kind: models.EventKindDetached})
	}
	if err != nil || livesOnDetached {
		slog.InfoContext(ctx, "wizard: program not taken back", "ns", req.Namespace, "pid", req.PID, "err", err)
		exec.Finish(domainRuntime.ExecutionOutcomeUnknown)
		return exec
	}

	s.beside.Open(req.ID)
	go func() {
		outcome := program.AwaitEnd(ctx)
		s.beside.Close(req.ID)
		exec.Finish(outcome)
	}()
	return exec
}

func (s *supervision) Run(
	ctx context.Context,
	req models.RunRequest,
	exec *models.ExecutionImpl,
	runSteps StepRunner,
) domainRuntime.ExecutionOutcome {
	if req.Beside != "" {
		return s.runBeside(ctx, req, exec, runSteps)
	}
	defer s.beside.Close(req.ID)
	defer s.forget(req, exec)
	s.beside.Close(req.Stops)
	req, err := s.halt(ctx, req, exec)
	if err != nil {
		slog.WarnContext(ctx, "wizard: cancelled before the program to stop was known", "ns", req.Namespace, "err", err)
		exec.Deliver(models.Event{Kind: models.EventKindStillRunning, Outcome: domainRuntime.ExecutionOutcomeCancelled})
		return domainRuntime.ExecutionOutcomeCancelled
	}
	program, err := s.programToStop(ctx, req)
	if err != nil {
		return leave(ctx, req, exec, err)
	}
	outcome := runSteps(ctx, req, program, exec)
	if program == nil {
		return outcome
	}
	return settleStop(ctx, req, program, outcome, exec)
}

func (s *supervision) runBeside(
	ctx context.Context,
	req models.RunRequest,
	exec *models.ExecutionImpl,
	runSteps StepRunner,
) domainRuntime.ExecutionOutcome {
	outcome := domainRuntime.ExecutionOutcomeCancelled
	s.beside.Run(ctx, req.Beside, func(
		ctx context.Context,
	) {
		program, err := s.programToStop(ctx, req)
		if err != nil {
			slog.WarnContext(ctx, "wizard: a run beside an arrow can't signal its program", "ns", req.Namespace, "err", err)
		}
		outcome = runSteps(ctx, req, program, exec)
	})
	return outcome
}

func (s *supervision) halt(
	ctx context.Context,
	req models.RunRequest,
	exec *models.ExecutionImpl,
) (models.RunRequest, error) {
	run := s.runToStop(req)
	if run == nil {
		return req, nil
	}
	run.Halt()
	program, isRunning, err := run.AwaitProgram(ctx)
	if err != nil {
		return req, err
	}
	isSaved := program.PID == req.PID && program.StartedAt == req.StartedAt
	req.PID, req.StartedAt = program.PID, program.StartedAt
	if isRunning && !isSaved {
		exec.Deliver(models.Event{Kind: models.EventKindPID, PID: program.PID, StartedAt: program.StartedAt, OfStopped: true})
	}
	return req, nil
}

func (s *supervision) programToStop(
	ctx context.Context,
	req models.RunRequest,
) (wizrt.Program, error) {
	if req.PID <= 0 {
		return nil, nil
	}
	program, err := s.runtime.Take(ctx, req.PID, req.StartedAt)
	if errors.Is(err, wizrt.ErrStartUnknown) {
		return nil, fmt.Errorf("it may be another program by now, so it isn't signalled: %w", err)
	}
	if err != nil {
		slog.WarnContext(ctx, "wizard: no program to stop", "ns", req.Namespace, "err", err)
		return nil, nil
	}
	return program, nil
}

func leave(
	ctx context.Context,
	req models.RunRequest,
	exec *models.ExecutionImpl,
	reason error,
) domainRuntime.ExecutionOutcome {
	failStop(ctx, req, exec, reason)
	exec.Deliver(models.Event{Kind: models.EventKindStillRunning, Outcome: domainRuntime.ExecutionOutcomeFailed})
	exec.Deliver(models.Event{Kind: models.EventKindDetached})
	return domainRuntime.ExecutionOutcomeUnknown
}

func failStop(
	ctx context.Context,
	req models.RunRequest,
	exec *models.ExecutionImpl,
	reason error,
) {
	slog.WarnContext(ctx, "wizard: stop failed", "ns", req.Namespace, "err", reason)
	if len(req.Steps) > 0 {
		exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: len(req.Steps) - 1, Err: reason})
	}
}

func settleStop(
	ctx context.Context,
	req models.RunRequest,
	program wizrt.Program,
	outcome domainRuntime.ExecutionOutcome,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	if outcome == domainRuntime.ExecutionOutcomeSuccess {
		outcome = awaitStop(ctx, req, program, exec)
	}
	if outcome == domainRuntime.ExecutionOutcomeSuccess || program.HasEnded(context.WithoutCancel(ctx)) {
		return outcome
	}

	exec.Deliver(models.Event{Kind: models.EventKindStillRunning, Outcome: outcome})
	return program.AwaitEnd(ctx)
}

func awaitStop(
	ctx context.Context,
	req models.RunRequest,
	program wizrt.Program,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	err := program.AwaitStop(ctx)
	if err == nil {
		return domainRuntime.ExecutionOutcomeSuccess
	}
	if ctx.Err() != nil {
		return domainRuntime.ExecutionOutcomeCancelled
	}

	failStop(ctx, req, exec, err)
	return domainRuntime.ExecutionOutcomeFailed
}
