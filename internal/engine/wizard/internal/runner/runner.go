package runner

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepdeps "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/dependencies"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
	stepexpose "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/expose"
	stepextract "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/extract"
	stepportable "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/portable"
	steprun "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/run"
	stepsignal "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/signal"
)

type Runner interface {
	Run(
		ctx context.Context,
		req models.RunRequest,
		exec *models.ExecutionImpl,
	) domainRuntime.ExecutionOutcome
	Execute(
		ctx context.Context,
		req models.RunRequest,
		s domainstep.Step,
		emit func(models.Event),
	) error
}

type runner struct {
	dispatch map[domainstep.StepType]dispatchFn
	shelf    shelf.Shelf
	exposer  stepexpose.Handler
}

func New(
	rt wizrt.Runtime,
	sh shelf.Shelf,
	depExec stepdeps.Executor,
	extractMaxBytes int64,
) Runner {
	r := &runner{
		dispatch: make(map[domainstep.StepType]dispatchFn),
		shelf:    sh,
		exposer:  stepexpose.NewHandler(sh),
	}

	adapt(r.dispatch, domainstep.StepTypeRun, steprun.NewHandler(rt))
	adapt(r.dispatch, domainstep.StepTypeFetch, stepdownload.NewHandler())
	adapt(r.dispatch, domainstep.StepTypeSignal, stepsignal.NewHandler(rt))
	adapt(r.dispatch, domainstep.StepTypeDependencies, stepdeps.NewHandler(depExec))
	adapt(r.dispatch, domainstep.StepTypeExtract, stepextract.NewHandler(extractMaxBytes))
	adapt(r.dispatch, domainstep.StepTypePortable, stepportable.NewHandler(extractMaxBytes))
	adapt(r.dispatch, domainstep.StepTypeUnexpose, wizstep.Handler[domainstep.UnexposeStep](r.exposer))

	return r
}

func (r *runner) Run(
	ctx context.Context,
	req models.RunRequest,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	outcome := domainRuntime.ExecutionOutcomeSuccess
	for i := 0; i < len(req.Steps) && outcome == domainRuntime.ExecutionOutcomeSuccess; {
		i, outcome = r.runFrom(ctx, req, i, exec)
	}

	if outcome == domainRuntime.ExecutionOutcomeSuccess && ctx.Err() != nil {
		return domainRuntime.ExecutionOutcomeCancelled
	}
	return outcome
}

func (r *runner) runFrom(
	ctx context.Context,
	req models.RunRequest,
	i int,
	exec *models.ExecutionImpl,
) (int, domainRuntime.ExecutionOutcome) {
	if ctx.Err() != nil {
		return i, domainRuntime.ExecutionOutcomeCancelled
	}

	batch := leadingExposeSteps(req.Steps[i:])
	if len(batch) == 0 {
		return i + 1, r.runStep(ctx, req, i, exec)
	}

	r.expose(ctx, req, i, batch, exec)
	return i + len(batch), domainRuntime.ExecutionOutcomeSuccess
}

func (r *runner) runStep(
	ctx context.Context,
	req models.RunRequest,
	i int,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	s := req.Steps[i]
	exec.Emit(models.Event{Kind: models.EventKindStepStarted, StepIndex: i})
	err := r.Execute(ctx, req, s, exec.Emit)

	if err == nil {
		exec.Emit(models.Event{Kind: models.EventKindStepCompleted, StepIndex: i})
		return domainRuntime.ExecutionOutcomeSuccess
	}

	if ctx.Err() != nil {
		return domainRuntime.ExecutionOutcomeCancelled
	}

	exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: i, Err: err})
	if s.ExitOnFailure() {
		return domainRuntime.ExecutionOutcomeFailed
	}
	slog.WarnContext(ctx, "wizard: non-fatal step failed", "ns", req.Namespace, "step", i, "type", s.Type(), "err", err)
	return domainRuntime.ExecutionOutcomeSuccess
}

func (r *runner) Execute(
	ctx context.Context,
	req models.RunRequest,
	s domainstep.Step,
	emit func(models.Event),
) error {
	fn, ok := r.dispatch[s.Type()]
	if !ok {
		return models.ErrUnknownStepType
	}

	sr := StepRequest(req, emit)
	if err := r.provisionApp(ctx, &sr, s); err != nil {
		return err
	}
	return fn(ctx, sr, s)
}

func (r *runner) provisionApp(
	ctx context.Context,
	sr *wizstep.Request,
	s domainstep.Step,
) error {
	run, ok := s.(domainstep.RunStep)
	if !ok || slices.Contains(run.AsWritten, domain.VarArrowApp) || !strings.Contains(run.Command.Resolve(sr.OSArch.String()), "${"+domain.VarArrowApp+"}") {
		return nil
	}
	app, err := r.shelf.AppEntry(ctx, sr.WorkDir)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	vars := make(map[string]string, len(sr.Vars)+1)
	for k, v := range sr.Vars {
		vars[k] = v
	}
	vars[domain.VarArrowApp] = app
	sr.Vars = vars
	return nil
}

func StepRequest(
	req models.RunRequest,
	emit func(models.Event),
) wizstep.Request {
	return wizstep.Request{
		NSKey:   req.Namespace.String(),
		WorkDir: req.WorkDir,
		Vars:    req.Variables,
		OSArch:  domain.CurrentOS(),
		PID:     req.PID,
		Emit:    emit,
		Holding: req.Holding,
	}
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

func (r *runner) expose(
	ctx context.Context,
	req models.RunRequest,
	first int,
	batch []domainstep.ExposeStep,
	exec *models.ExecutionImpl,
) {
	results := r.exposer.Expose(ctx, StepRequest(req, exec.Emit), batch)
	for k, res := range results {
		reportExposed(ctx, req, first+k, res, exec)
	}
}

func reportExposed(
	ctx context.Context,
	req models.RunRequest,
	i int,
	res stepexpose.Result,
	exec *models.ExecutionImpl,
) {
	exec.Emit(models.Event{Kind: models.EventKindStepStarted, StepIndex: i})
	if res.Err == nil {
		exec.Emit(models.Event{Kind: models.EventKindStepCompleted, StepIndex: i, Note: res.Note})
		return
	}
	exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: i, Err: res.Err})
	slog.WarnContext(ctx, "wizard: expose step failed", "ns", req.Namespace, "step", i, "err", res.Err)
}

func adapt[S domainstep.Step](
	dispatch map[domainstep.StepType]dispatchFn,
	t domainstep.StepType,
	h wizstep.Handler[S],
) {
	dispatch[t] = adapted[S]{handler: h}.execute
}
