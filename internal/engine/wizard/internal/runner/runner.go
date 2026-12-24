package runner

import (
	"context"
	"fmt"
	"log/slog"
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

type dispatchFn = func(context.Context, wizstep.Request, domainstep.Step) error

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
	for i := 0; i < len(req.Steps); i++ {
		if ctx.Err() != nil {
			return domainRuntime.ExecutionOutcomeCancelled
		}

		if batch := leadingExposeSteps(req.Steps[i:]); len(batch) > 0 {
			r.expose(ctx, req, i, batch, exec)
			i += len(batch) - 1
			continue
		}

		s := req.Steps[i]
		exec.Emit(models.Event{Kind: models.EventKindStepStarted, StepIndex: i})
		err := r.Execute(ctx, req, s, exec.Emit)

		if err == nil {
			exec.Emit(models.Event{Kind: models.EventKindStepCompleted, StepIndex: i})
			continue
		}

		if ctx.Err() != nil {
			return domainRuntime.ExecutionOutcomeCancelled
		}

		exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: i, Err: err})
		if s.ExitOnFailure() {
			return domainRuntime.ExecutionOutcomeFailed
		}
		slog.WarnContext(ctx, "wizard: non-fatal step failed", "ns", req.Namespace, "step", i, "type", s.Type(), "err", err)
	}

	if ctx.Err() != nil {
		return domainRuntime.ExecutionOutcomeCancelled
	}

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

	sr := stepRequest(req, emit)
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
	if !ok || !strings.Contains(run.Command.Resolve(sr.OSArch.String()), "${"+domain.VarArrowApp+"}") {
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

func stepRequest(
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
	}
}

func leadingExposeSteps(
	steps []domainstep.Step,
) []domainstep.ExposeStep {
	var batch []domainstep.ExposeStep
	for _, s := range steps {
		e, ok := s.(domainstep.ExposeStep)
		if !ok {
			break
		}
		batch = append(batch, e)
	}
	return batch
}

func (r *runner) expose(
	ctx context.Context,
	req models.RunRequest,
	first int,
	batch []domainstep.ExposeStep,
	exec *models.ExecutionImpl,
) {
	results := r.exposer.Expose(ctx, stepRequest(req, exec.Emit), batch)
	for k, res := range results {
		exec.Emit(models.Event{Kind: models.EventKindStepStarted, StepIndex: first + k})
		if res.Err != nil {
			exec.Emit(models.Event{Kind: models.EventKindStepFailed, StepIndex: first + k, Err: res.Err})
			slog.WarnContext(ctx, "wizard: expose step failed", "ns", req.Namespace, "step", first+k, "err", res.Err)
			continue
		}
		exec.Emit(models.Event{Kind: models.EventKindStepCompleted, StepIndex: first + k, Note: res.Note})
	}
}

func adapt[S domainstep.Step](
	dispatch map[domainstep.StepType]dispatchFn,
	t domainstep.StepType,
	h wizstep.Handler[S],
) {
	dispatch[t] = func(ctx context.Context, req wizstep.Request, s domainstep.Step) error {
		typed, ok := s.(S)
		if !ok {
			return fmt.Errorf("adapt: step type mismatch: expected %T, got %T", *new(S), s)
		}
		return h.Execute(ctx, req, typed)
	}
}
