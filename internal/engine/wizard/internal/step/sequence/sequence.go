package sequence

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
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

type Sequence interface {
	Run(
		ctx context.Context,
		req models.RunRequest,
		program wizrt.Program,
		exec *models.ExecutionImpl,
	) domainRuntime.ExecutionOutcome
	Step(
		ctx context.Context,
		req models.RunRequest,
		s domainstep.Step,
	) error
}

type dispatchFn = func(context.Context, wizstep.Request, domainstep.Step) error

type walker struct {
	dispatch map[domainstep.StepType]dispatchFn
	shelf    shelf.Shelf
	exposer  stepexpose.Handler
	fetcher  stepdownload.Handler
}

func New(
	rt wizrt.Runtime,
	sh shelf.Shelf,
	exposer stepexpose.Handler,
	downloads fns.Line,
	depExec stepdeps.Executor,
	extractMaxBytes int64,
) Sequence {
	w := &walker{
		dispatch: make(map[domainstep.StepType]dispatchFn),
		shelf:    sh,
		exposer:  exposer,
		fetcher:  stepdownload.NewHandler(downloads),
	}

	adapt(w.dispatch, domainstep.StepTypeRun, steprun.NewHandler(rt))
	adapt(w.dispatch, domainstep.StepTypeFetch, wizstep.Handler[domainstep.FetchStep](w.fetcher))
	adapt(w.dispatch, domainstep.StepTypeSignal, stepsignal.NewHandler())
	adapt(w.dispatch, domainstep.StepTypeDependencies, stepdeps.NewHandler(depExec))
	adapt(w.dispatch, domainstep.StepTypeExtract, stepextract.NewHandler(extractMaxBytes))
	adapt(w.dispatch, domainstep.StepTypePortable, stepportable.NewHandler(extractMaxBytes))
	adapt(w.dispatch, domainstep.StepTypeUnexpose, wizstep.Handler[domainstep.UnexposeStep](w.exposer))

	return w
}

func (w *walker) Run(
	ctx context.Context,
	req models.RunRequest,
	program wizrt.Program,
	exec *models.ExecutionImpl,
) domainRuntime.ExecutionOutcome {
	stepReq := stepRequest(req, exec.Emit)
	stepReq.Program = program

	for i := 0; i < len(req.Steps); i++ {
		if ctx.Err() != nil || exec.IsHalted() {
			return domainRuntime.ExecutionOutcomeCancelled
		}

		if batch := stepexpose.Leading(req.Steps[i:]); len(batch) > 0 {
			w.expose(ctx, req, i, batch, exec)
			i += len(batch) - 1
			continue
		}

		s := req.Steps[i]
		exec.Emit(models.Event{Kind: models.EventKindStepStarted, StepIndex: i})
		stepCtx, endStep := ctx, func() {}
		if s.Type() == domainstep.StepTypeFetch {
			stepCtx, endStep = exec.UntilHalted(ctx)
		}
		err := w.executeStep(stepCtx, stepReq, s)
		isEnded := stepCtx.Err() != nil || errors.Is(err, fns.ErrCancelled)
		endStep()

		if err == nil {
			exec.Emit(models.Event{Kind: models.EventKindStepCompleted, StepIndex: i})
			continue
		}

		if isEnded {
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

	w.fetcher.Sweep(stepReq, req.Steps)
	return domainRuntime.ExecutionOutcomeSuccess
}

func (w *walker) Step(
	ctx context.Context,
	req models.RunRequest,
	s domainstep.Step,
) error {
	return w.executeStep(ctx, stepRequest(req, nil), s)
}

func (w *walker) executeStep(
	ctx context.Context,
	sr wizstep.Request,
	s domainstep.Step,
) error {
	fn, ok := w.dispatch[s.Type()]
	if !ok {
		return models.ErrUnknownStepType
	}

	if err := w.provisionApp(ctx, &sr, s); err != nil {
		return err
	}
	return fn(ctx, sr, s)
}

func (w *walker) provisionApp(
	ctx context.Context,
	sr *wizstep.Request,
	s domainstep.Step,
) error {
	run, ok := s.(domainstep.RunStep)
	if !ok || !strings.Contains(run.Command.Resolve(sr.OSArch.String()), "${"+domain.VarArrowApp+"}") {
		return nil
	}
	app, err := w.shelf.AppEntry(ctx, sr.WorkDir)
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
		Emit:    emit,

		OutputPath: req.OutputPath,
	}
}

func (w *walker) expose(
	ctx context.Context,
	req models.RunRequest,
	first int,
	batch []domainstep.ExposeStep,
	exec *models.ExecutionImpl,
) {
	results := w.exposer.Expose(ctx, stepRequest(req, exec.Emit), batch)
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
