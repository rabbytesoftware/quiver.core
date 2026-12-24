package runner

import (
	"context"
	"log/slog"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	stepexpose "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/expose"
)

type run struct {
	runner *runner
	req    models.RunRequest
	target models.Target
	exec   *models.ExecutionImpl
}

func (r *run) steps(
	ctx context.Context,
) domainRuntime.ExecutionOutcome {
	outcome := domainRuntime.ExecutionOutcomeSuccess
	for i := 0; i < len(r.req.Steps) && outcome == domainRuntime.ExecutionOutcomeSuccess; {
		i, outcome = r.from(ctx, i)
	}

	if outcome == domainRuntime.ExecutionOutcomeSuccess && ctx.Err() != nil {
		return domainRuntime.ExecutionOutcomeCancelled
	}
	return outcome
}

func (r *run) from(
	ctx context.Context,
	i int,
) (int, domainRuntime.ExecutionOutcome) {
	if ctx.Err() != nil || r.isHalted() {
		return i, domainRuntime.ExecutionOutcomeCancelled
	}

	batch := leadingExposeSteps(r.req.Steps[i:])
	if len(batch) == 0 {
		return i + 1, r.step(ctx, i)
	}

	r.expose(ctx, i, batch)
	return i + len(batch), domainRuntime.ExecutionOutcomeSuccess
}

func (r *run) isHalted() bool {
	select {
	case <-r.exec.Halted():
		return true
	default:
		return false
	}
}

func (r *run) step(
	ctx context.Context,
	i int,
) domainRuntime.ExecutionOutcome {
	s := r.req.Steps[i]
	ctx, cancel := r.untilHalted(ctx, s)
	defer cancel()

	r.exec.Emit(models.Event{Kind: models.EventKindStepStarted, StepIndex: i})
	begin := r.req.Output.End()
	request := r.runner.stepRequest(r.req, r.target, r.exec.Emit)
	request.Record = r.exec.Record
	err := r.runner.execute(ctx, request, s)
	if err == nil {
		r.exec.Emit(models.Event{Kind: models.EventKindStepCompleted, StepIndex: i})
		return domainRuntime.ExecutionOutcomeSuccess
	}

	if ctx.Err() != nil {
		return domainRuntime.ExecutionOutcomeCancelled
	}

	printed := models.Passage{From: begin, To: r.req.Output.End()}
	r.exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: i, Err: err, Printed: printed})
	if s.ExitOnFailure() {
		return domainRuntime.ExecutionOutcomeFailed
	}
	slog.WarnContext(ctx, "wizard: non-fatal step failed", "ns", r.req.Namespace, "step", i, "type", s.Type(), "err", err)
	return domainRuntime.ExecutionOutcomeSuccess
}

func (r *run) untilHalted(
	ctx context.Context,
	s domainstep.Step,
) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	if s.Type() != domainstep.StepTypeRun {
		go cancelWhenHalted(ctx, cancel, r.exec.Halted())
	}
	return ctx, cancel
}

func cancelWhenHalted(
	ctx context.Context,
	cancel context.CancelFunc,
	halted <-chan struct{},
) {
	select {
	case <-ctx.Done():
	case <-halted:
		cancel()
	}
}

func (r *run) expose(
	ctx context.Context,
	first int,
	batch []domainstep.ExposeStep,
) {
	results := r.runner.exposer.Expose(ctx, r.runner.stepRequest(r.req, r.target, r.exec.Emit), batch)
	for k, res := range results {
		r.reportExposed(ctx, first+k, res)
	}
}

func (r *run) reportExposed(
	ctx context.Context,
	i int,
	res stepexpose.Result,
) {
	r.exec.Emit(models.Event{Kind: models.EventKindStepStarted, StepIndex: i})
	if res.Err == nil {
		r.exec.Emit(models.Event{Kind: models.EventKindStepCompleted, StepIndex: i, Note: res.Note})
		return
	}
	r.exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: i, Err: res.Err})
	slog.WarnContext(ctx, "wizard: expose step failed", "ns", r.req.Namespace, "step", i, "err", res.Err)
}

func leadingExposeSteps(
	steps []domainstep.Step,
) []domainstep.ExposeStep {
	var batch []domainstep.ExposeStep
	next, ok := exposeStepAt(steps, 0)
	for ok {
		batch = append(batch, next)
		next, ok = exposeStepAt(steps, len(batch))
	}
	return batch
}

func exposeStepAt(
	steps []domainstep.Step,
	i int,
) (domainstep.ExposeStep, bool) {
	if i >= len(steps) {
		return domainstep.ExposeStep{}, false
	}
	s, ok := steps[i].(domainstep.ExposeStep)
	return s, ok
}
