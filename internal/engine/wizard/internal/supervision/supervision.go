package supervision

import (
	"context"
	"errors"
	"log/slog"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

func Resume(
	ctx context.Context,
	runtime wizrt.Runtime,
	req models.RunRequest,
	opensSurface func(steps []domainstep.Step) bool,
) models.Execution {
	exec := models.NewExecution()
	program, err := runtime.Take(ctx, req.PID, req.StartedAt)
	livesOnDetached := errors.Is(err, wizrt.ErrStartUnknown) || err == nil && opensSurface(req.Steps)
	if livesOnDetached {
		exec.Emit(models.Event{Kind: models.EventKindDetached})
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

func Run(
	ctx context.Context,
	runtime wizrt.Runtime,
	req models.RunRequest,
	exec *models.ExecutionImpl,
	runSteps func(
		ctx context.Context,
		req models.RunRequest,
		program wizrt.Program,
		exec *models.ExecutionImpl,
	) domainRuntime.ExecutionOutcome,
) domainRuntime.ExecutionOutcome {
	program := programToStop(ctx, runtime, req)
	outcome := runSteps(ctx, req, program, exec)
	if program == nil {
		return outcome
	}
	return settleStop(ctx, req, program, outcome, exec)
}

func programToStop(
	ctx context.Context,
	runtime wizrt.Runtime,
	req models.RunRequest,
) wizrt.Program {
	if req.PID <= 0 {
		return nil
	}
	program, err := runtime.Take(ctx, req.PID, req.StartedAt)
	if err != nil {
		slog.WarnContext(ctx, "wizard: no program to stop", "ns", req.Namespace, "err", err)
		return nil
	}
	return program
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

	slog.WarnContext(ctx, "wizard: stop failed", "ns", req.Namespace, "err", err)
	if len(req.Steps) > 0 {
		exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: len(req.Steps) - 1, Err: err})
	}
	return domainRuntime.ExecutionOutcomeFailed
}
