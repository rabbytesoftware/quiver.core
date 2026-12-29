package supervision

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/supervision/internal/beside"
)

const endLimit = 30 * time.Second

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
	EndProgram(
		ctx context.Context,
		run models.RunRequest,
	) error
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
	current, err := s.halt(ctx, req)
	if err != nil {
		slog.WarnContext(ctx, "wizard: cancelled before the program to stop was known", "ns", req.Namespace, "err", err)
		exec.Deliver(models.Event{Kind: models.EventKindStillRunning, Outcome: domainRuntime.ExecutionOutcomeCancelled})
		return domainRuntime.ExecutionOutcomeCancelled
	}
	if current.PID > 0 && (current.PID != req.PID || current.StartedAt != req.StartedAt) {
		exec.Deliver(models.Event{Kind: models.EventKindPID, PID: current.PID, StartedAt: current.StartedAt, OfStopped: true})
	}
	program, err := s.programToStop(ctx, current)
	if err != nil {
		return leave(ctx, req, exec, err)
	}
	outcome := runSteps(ctx, current, program, exec)
	if program == nil {
		return outcome
	}
	return settleStop(ctx, req, program, outcome, exec)
}

func (s *supervision) EndProgram(
	ctx context.Context,
	run models.RunRequest,
) error {
	limited, cancel := context.WithTimeout(ctx, endLimit)
	defer cancel()
	run.Stops = run.ID
	current, err := s.halt(limited, run)
	if err != nil {
		return fmt.Errorf("end program: %w", err)
	}
	program, err := s.programToStop(limited, current)
	if err != nil || program == nil {
		return err
	}
	err = program.Signal(limited, domainstep.SignalKindKill)
	if err != nil && !errors.Is(err, wizrt.ErrProgramGone) {
		return fmt.Errorf("end program: %w", err)
	}
	return program.AwaitStop(limited)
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
) (models.RunRequest, error) {
	run := s.runToStop(req)
	if run == nil {
		return req, nil
	}
	run.Halt()
	program, _, err := run.AwaitProgram(ctx)
	req.PID, req.StartedAt = program.PID, program.StartedAt
	return req, err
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
	exec.Deliver(models.Event{Kind: models.EventKindStillRunning, Outcome: failStop(ctx, req, exec, reason)})
	exec.Deliver(models.Event{Kind: models.EventKindDetached})
	return domainRuntime.ExecutionOutcomeUnknown
}

func settleStop(
	ctx context.Context,
	req models.RunRequest,
	program wizrt.Program,
	outcome domainRuntime.ExecutionOutcome,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	if outcome == domainRuntime.ExecutionOutcomeSuccess {
		err := program.AwaitStop(ctx)
		if err == nil {
			return outcome
		}
		outcome = failStop(ctx, req, exec, err)
	}
	if program.HasEnded(context.WithoutCancel(ctx)) {
		return outcome
	}
	exec.Deliver(models.Event{Kind: models.EventKindStillRunning, Outcome: outcome})
	return program.AwaitEnd(ctx)
}

func failStop(
	ctx context.Context,
	req models.RunRequest,
	exec *models.ExecutionImpl,
	reason error,
) domainRuntime.ExecutionOutcome {
	if ctx.Err() != nil {
		return domainRuntime.ExecutionOutcomeCancelled
	}
	slog.WarnContext(ctx, "wizard: stop failed", "ns", req.Namespace, "err", reason)
	if len(req.Steps) > 0 {
		exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: len(req.Steps) - 1, Err: reason})
	}
	return domainRuntime.ExecutionOutcomeFailed
}
