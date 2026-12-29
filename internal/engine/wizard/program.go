package wizard

import (
	"context"
	"errors"
	"log/slog"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

func (w *wizard) Resume(
	ctx context.Context,
	req RunRequest,
) Execution {
	exec := models.NewExecution()
	program, err := w.runtime.Take(ctx, req.PID, req.StartedAt)
	livesOnDetached := errors.Is(err, wizrt.ErrStartUnknown) || err == nil && opensSurface(req.Steps)
	if livesOnDetached {
		exec.Emit(Event{Kind: EventKindDetached})
	}
	if err != nil || livesOnDetached {
		slog.InfoContext(ctx, "wizard: program not taken back", "ns", req.Namespace, "pid", req.PID, "err", err)
		exec.Finish(domainRuntime.ExecutionOutcomeUnknown)
		return exec
	}

	go func() {
		exec.Finish(program.AwaitEnd(ctx))
	}()
	return exec
}

func (w *wizard) runSteps(
	ctx context.Context,
	req RunRequest,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	stepReq := stepRequest(req, exec.Emit)
	stepReq.Program = w.programToStop(ctx, req)

	outcome := w.runEachStep(ctx, req, stepReq, exec)
	if stepReq.Program == nil {
		return outcome
	}
	return settleStop(ctx, req, stepReq.Program, outcome, exec)
}

func (w *wizard) programToStop(
	ctx context.Context,
	req RunRequest,
) wizrt.Program {
	if req.PID <= 0 {
		return nil
	}
	program, err := w.runtime.Take(ctx, req.PID, req.StartedAt)
	if err != nil {
		slog.WarnContext(ctx, "wizard: no program to stop", "ns", req.Namespace, "err", err)
		return nil
	}
	return program
}

func settleStop(
	ctx context.Context,
	req RunRequest,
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

	exec.Deliver(Event{Kind: EventKindStillRunning, Outcome: outcome})
	return program.AwaitEnd(ctx)
}

func awaitStop(
	ctx context.Context,
	req RunRequest,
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

	slog.WarnContext(ctx, "wizard: stop failed", "ns", req.Namespace, "err", err)
	if len(req.Steps) > 0 {
		exec.Emit(Event{Kind: EventKindStepFailed, StepIndex: len(req.Steps) - 1, Err: err})
	}
	return domainRuntime.ExecutionOutcomeFailed
}
